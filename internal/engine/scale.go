package engine

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/getstackit/trib/adapter"
	cfg "github.com/getstackit/trib/internal/config"
)

const (
	scaleEvery = 5 * time.Second
	scaleAfter = 15 * time.Second // how long a check waits before it is worth another worker
	scaleIdle  = time.Minute      // how long to keep a completely idle pool
	scaleSpare = 2 * time.Minute  // how long demand must fit on fewer workers
	scaleAgain = time.Minute      // how often the adapter hears the number, in case a worker is gone
	scaleSlow  = 5 * time.Minute  // how long a new worker can take to show up
	// A cloud can replace busy workers to change their number, and gives them about ten minutes to
	// finish. A check that has run this long, or usually does, may need more than that.
	scaleLong = 5 * time.Minute
)

// Scale says how many workers there may be.
type Scale struct{ Min, Max int }

// ParseScale reads a range such as 1-4.
func ParseScale(s string) (Scale, error) {
	low, high, ok := strings.Cut(s, "-")
	least, err1 := strconv.Atoi(low)
	most, err2 := strconv.Atoi(high)
	if !ok || err1 != nil || err2 != nil || least < 0 || most < max(least, 1) {
		return Scale{}, fmt.Errorf("-scale needs the fewest and the most workers, such as 1-4, and not %q", s)
	}
	return Scale{least, most}, nil
}

// load is what a pool has to do and what it has for that.
type load struct {
	workers  int
	each     int  // how many checks one of them runs at once
	busy     int  // workers running checks, regardless of how many each runs
	draining bool // a departing worker is still finishing a check
	long     bool // a check runs that could need more time than a departing worker gets
	pending  bool // a new check or merge question, even before it can cause scale-up
	waiting  int  // checks that have waited for a while and that another worker would help
	aside    bool // there is something that nobody waits for
	asks     bool // there is a step that only answers something, which comes back all the time
}

// scaler works out how many workers there should be. It knows nothing of how they come and
// go: something else starts and stops them, and they show up by connecting.
type scaler struct {
	Scale
	want     int
	since    time.Time      // when it last wanted more
	used     time.Time      // when there was last something to do
	canDrain bool           // the adapter can let checks finish during a resize
	recent   []workerDemand // busy machines since the last rollout settled
	asked    time.Time      // when there was last a question for a step
}

type workerDemand struct {
	at   time.Time
	busy int
}

// peak returns the busiest the pool has been in the last two minutes. Keep
// the observation at the start of the window even when polls are uneven.
// Until we have a full window, keep all the workers.
func (s *scaler) peak(now time.Time, busy int) int {
	s.recent = append(s.recent, workerDemand{now, busy})
	start := now.Add(-scaleSpare)
	for len(s.recent) > 1 && !s.recent[1].at.After(start) {
		s.recent = s.recent[1:]
	}
	if s.recent[0].at.After(start) {
		return s.want
	}
	for _, sample := range s.recent {
		busy = max(busy, sample.busy)
	}
	return busy
}

// decide returns how many workers there should be now. More come only once those it wanted
// before are there, so that a slow start doesn't look like a lack of workers.
func (s *scaler) decide(now time.Time, l load) int {
	least := s.Min
	if s.since.IsZero() {
		s.since = now // those that there should be at least are on their way
	}
	pending := l.waiting > 0 || l.aside || l.pending || l.draining
	if l.asks {
		s.asked = now
	}
	// Such questions keep one worker, but never more.
	if !s.asked.IsZero() && now.Sub(s.asked) < scaleIdle {
		least = max(least, 1)
	}
	if s.used.IsZero() || l.busy > 0 || pending {
		s.used = now
	}
	s.want = min(max(s.want, least), s.Max)

	// A resize may replace every worker. Start measuring spare capacity
	// again after any unsafe period, backlog or change in the target.
	spare := s.canDrain && !pending && !l.long && l.workers == s.want && l.busy < s.want && least < s.want
	if !spare {
		s.recent = nil
	}

	switch {
	case l.waiting > 0 && (l.workers >= s.want || now.Sub(s.since) > scaleSlow):
		each := max(l.each, 1)
		if more := min(max(l.workers, s.want)+(l.waiting+each-1)/each, s.Max); more > s.want {
			s.want, s.since = more, now
		}
	case l.aside && s.want == 0:
		s.want, s.since = 1, now
	case now.Sub(s.used) >= scaleIdle:
		s.want = least
		s.recent = nil
	case spare:
		peak := s.peak(now, l.busy)
		if l.busy > 0 && peak < s.want {
			s.want = max(least, peak)
			s.recent = nil
		}
	}
	return s.want
}

// load looks at what there is to do. A check of a kind that none of the workers take doesn't
// count, because another one like them wouldn't either.
func (p *Pool) load() (l load) {
	p.mu.Lock()
	defer p.mu.Unlock()
	l.pending = len(p.questions) > 0
	asks := map[*poolWorker]int{}
	for _, t := range p.running {
		if t.worker != nil && (time.Since(t.given) >= scaleLong || t.job.Limit > time.Duration(watchLimits.times)*scaleLong) {
			l.long = true
		}
		if step, ok := t.job.step(); ok && step.Asks && t.worker != nil {
			asks[t.worker]++
			l.asks = true
		}
	}
	for _, w := range p.workers {
		if w.closing && w.busy > 0 {
			l.draining = true
		}
		if p.open(w) {
			l.workers++
			if w.load() > asks[w] {
				l.busy++
			}
			l.each = max(l.each, w.Most)
		}
	}
	for _, t := range p.waiting {
		step, _ := t.job.step()
		switch {
		case l.workers > 0 && !p.served(t.job):
		case step.Asks:
			l.asks = true
		case t.job.Aside:
			l.aside = true
		case l.workers == 0 || time.Since(t.queued) >= scaleAfter:
			l.waiting++
		default:
			l.pending = true
		}
	}
	return l
}

// Scale has an adapter start and stop workers, as many as there is work for.
func (t *Trib) Scale(name string, scale Scale) error {
	pool, ok := t.backend.(*Pool)
	if !ok {
		return fmt.Errorf("-scale needs -workers")
	}
	if err := checkScaler(name); err != nil {
		return err
	}
	pool.most = scale.Max
	pool.scale = func(ctx context.Context) { pool.keep(ctx, scale, askForWorkers(ctx, t.repo, name, pool.password)) }
	return nil
}

func checkScaler(name string) error {
	if !cfg.ValidName(name) {
		return fmt.Errorf("-scale-with needs the name of an adapter, in lowercase letters, digits, - or _, and not %q", name)
	}
	return nil
}

func askForWorkers(ctx context.Context, repo Repo, name, password string) func(int) (adapter.WorkersAnswer, error) {
	return func(want int) (adapter.WorkersAnswer, error) {
		var answer adapter.WorkersAnswer
		err := repo.askAdapter(ctx, "trib-workers-"+name, adapter.WorkersRequest{Version: adapter.Version, Ask: "workers", Want: want}, &answer,
			WorkPasswordVariable+"="+password)
		return answer, err
	}
}

// startScaling returns a shutdown function that waits for the last adapter
// call to finish before Watch releases the pool.
func (p *Pool) startScaling(ctx context.Context) func() {
	if p.scale == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { p.scale(ctx) })
	return func() { cancel(); wg.Wait() }
}

// keep makes sure that there are as many workers as there should be, until ctx is cancelled.
// Those that are there then stay, for the next trib watch.
func (p *Pool) keep(ctx context.Context, scale Scale, ask func(want int) (adapter.WorkersAnswer, error)) {
	keepWorkers(ctx, scale, p.out, p.load, func(want int) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.wanted = &want
	}, ask)
}

func keepWorkers(ctx context.Context, scale Scale, out io.Writer, look func() load, wants func(int), ask func(want int) (adapter.WorkersAnswer, error)) {
	// Workers that are still there from before connect first. They may talk to the last trib
	// watch until that ends, and to ask for fewer meanwhile would replace them all for nothing.
	began := time.Now()
	pause(ctx, scaleAfter)
	for ctx.Err() == nil && look().workers == 0 && time.Since(began) < scaleAgain {
		pause(ctx, scaleEvery)
	}
	pause(ctx, scaleEvery) // for the others, which come at about the same time
	s := scaler{Scale: scale, want: look().workers}
	asked, said, trouble := time.Time{}, -1, ""
	for ctx.Err() == nil {
		l := look()
		want := s.decide(time.Now(), l)
		wants(want)
		if want != said || time.Since(asked) >= scaleAgain {
			answer, err := ask(want)
			if ctx.Err() != nil {
				return
			}
			s.canDrain = err == nil && answer.CanDrain && answer.Have == want
			// A deployment can refuse a reduction. Measure spare capacity
			// again instead of retrying it a minute later under a new load.
			if want < said && l.busy > 0 && err == nil && answer.Have > want {
				s.want = min(said, answer.Have)
			}
			why := answer.Why
			if err != nil {
				why = err.Error()
			}
			if want != said {
				fmt.Fprintf(out, "wants %s\n", plural(want, "worker"))
			}
			if why != trouble && why != "" {
				fmt.Fprintf(out, "about starting workers: %s\n", why)
			}
			asked, said, trouble = time.Now(), want, why
		}
		pause(ctx, scaleEvery)
	}
}
