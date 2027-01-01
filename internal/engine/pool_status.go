package engine

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// tell lets whoever reports the status know that it changed.
func (p *Pool) tell() {
	select {
	case p.news <- struct{}{}:
	default:
	}
}

// PoolStatus is what workers there are, and what waits for one.
type PoolStatus struct {
	OnDemand []OnDemandWorker `json:"on_demand,omitempty"`
	Workers  []WorkerStatus   `json:"workers"`
	Wanted   *int             `json:"wanted,omitempty"`   // how many there should be, if that changes
	Waiting  map[string]int   `json:"waiting,omitempty"`  // jobs, by kind
	NoTaker  []string         `json:"no_taker,omitempty"` // kinds that wait and that no worker takes
	// Crowded is how many batches of work are tried at once, if that is more than there can be
	// workers. They then slow each other down, and all of it lands later.
	Crowded int       `json:"crowded,omitempty"`
	Room    int       `json:"room,omitempty"` // the workers that there can be, if it is crowded
	Next    []PoolJob `json:"next,omitempty"` // the jobs that wait, in the order they came, but not all of many
}

// PoolJob is a job that runs on a worker or waits for one.
type PoolJob struct {
	Step   string    `json:"step,omitempty"` // progress inside a deployment job
	URL    string    `json:"url,omitempty"`  // link to the external job
	Check  CheckName `json:"check"`
	Kind   StageName `json:"kind"`
	Commit string    `json:"commit,omitempty"` // unless the check only gets some of its files
	Aside  bool      `json:"aside,omitempty"`  // nobody waits for the answer
	Since  time.Time `json:"since"`            // when it started, or began to wait
	Tape   string    `json:"tape,omitempty"`   // see CheckStatus
}

// mostNext is how many of the jobs that wait the status names.
const mostNext = 20

func (t *task) status(since time.Time) PoolJob {
	j := PoolJob{Check: t.job.Check, Kind: t.job.Kind, Commit: t.job.Commit, Aside: t.job.Aside, Since: since}
	if t.job.Files != nil {
		j.Commit = ""
	}
	if t.job.Tape != nil {
		j.Tape = t.job.Tape.id
	}
	return j
}

// WorkerStatus is one of them.
type WorkerStatus struct {
	Offer
	Running map[string]int `json:"running,omitempty"`
	Jobs    []PoolJob      `json:"jobs,omitempty"` // the same ones, longest first
	Done    []PoolDone     `json:"done,omitempty"` // the last ones that it finished, newest first
}

// PoolDone is a job that a worker finished.
type PoolDone struct {
	Memory     Memory `json:"memory,omitempty"`
	Unanswered bool   `json:"unanswered,omitempty"`
	PoolJob
	State   CheckState `json:"state"` // passed or failed
	Seconds float64    `json:"seconds"`
}

// tries hears how many batches of work are tried at once. If the most workers that there can be
// are known already, it says right away if those are too few.
func (p *Pool) tries(batches int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.batches = batches; p.most > 0 && batches > p.most {
		fmt.Fprintln(p.out, crowded(batches, p.most))
	}
}

func crowded(batches, room int) string {
	return fmt.Sprintf("failure isolation allows up to %d concurrent runs with at most %s. Use -split-concurrency %d or add workers", batches, plural(room, "worker"), room)
}

func (p *Pool) changes() <-chan struct{} { return p.news }

func (p *Pool) status() *PoolStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := &PoolStatus{Workers: []WorkerStatus{}, OnDemand: p.onDemandStatus()}
	if p.wanted != nil {
		s.Wanted = new(*p.wanted)
	}
	jobs := map[*poolWorker][]PoolJob{}
	for _, t := range p.running {
		jobs[t.worker] = append(jobs[t.worker], t.status(t.given))
	}
	for _, w := range p.workers {
		if p.here(w) {
			slices.SortFunc(jobs[w], func(a, b PoolJob) int { return a.Since.Compare(b.Since) })
			running := maps.Clone(w.running)
			maps.DeleteFunc(running, func(_ string, n int) bool { return n == 0 })
			offer := w.Offer
			offer.Take = maps.Clone(offer.Take)
			s.Workers = append(s.Workers, WorkerStatus{offer, running, jobs[w], slices.Clone(w.done)})
		}
	}
	if room := max(p.most, len(s.Workers)); room > 0 && p.batches > room {
		s.Crowded, s.Room = p.batches, room
	}
	slices.SortFunc(s.Workers, func(a, b WorkerStatus) int { return cmp.Compare(a.Name, b.Name) })
	for _, t := range p.waiting {
		if len(s.Next) < mostNext {
			s.Next = append(s.Next, t.status(t.queued))
		}
		if s.Waiting == nil {
			s.Waiting = map[string]int{}
		}
		kind := string(t.job.Kind)
		if s.Waiting[kind]++; s.Waiting[kind] == 1 && !p.served(t.job) {
			s.NoTaker = append(s.NoTaker, kind)
		}
	}
	return s
}

func (s *PoolStatus) String() string {
	var b strings.Builder
	for _, w := range s.OnDemand {
		status := "installed"
		if w.Observed {
			status = "reported by deployment"
		} else if !w.Installed {
			status = "missing adapter"
		}
		fmt.Fprintf(&b, "%s on demand, %s, %d running", w.Name, status, len(w.Jobs))
		if len(w.Queued) > 0 {
			fmt.Fprintf(&b, ", %d queued", len(w.Queued))
		}
		b.WriteByte('\n')
	}
	if len(s.Workers) == 0 && len(s.OnDemand) == 0 {
		b.WriteString("no workers are connected\n")
	}
	for _, w := range s.Workers {
		b.WriteString(w.Name)
		if w.On != "" {
			fmt.Fprintf(&b, " on %s", w.On)
		}
		fmt.Fprintf(&b, " takes %s", w.Offer)
		if len(w.Running) > 0 {
			fmt.Fprintf(&b, "; runs %s", counts(w.Running))
		}
		if len(w.Elsewhere) > 0 {
			fmt.Fprintf(&b, "; for other projects %s", counts(w.Elsewhere))
		}
		if w.VisibleCPUs > 0 {
			fmt.Fprintf(&b, ", %s", plural(w.VisibleCPUs, "visible CPU"))
		}
		b.WriteString(w.WorkerMemory.description())
		var peaks []string
		seen := map[CheckName]bool{}
		for _, done := range w.Done {
			if done.Memory > 0 && !seen[done.Check] {
				peaks = append(peaks, fmt.Sprintf("%s %s", done.Check, done.Memory))
				seen[done.Check] = true
			}
		}
		if len(peaks) > 0 {
			fmt.Fprintf(&b, "\n  recent peak app memory: %s", strings.Join(peaks, ", "))
		}
		b.WriteString("\n")
	}
	if s.Wanted != nil && *s.Wanted != len(s.Workers) {
		fmt.Fprintf(&b, "there should be %s\n", plural(*s.Wanted, "worker"))
	}
	if len(s.Waiting) > 0 {
		fmt.Fprintf(&b, "waiting for a worker: %s\n", counts(s.Waiting))
	}
	if len(s.NoTaker) > 0 {
		fmt.Fprintf(&b, "no worker takes %s\n", strings.Join(s.NoTaker, ", "))
	}
	if s.Crowded > 0 {
		b.WriteString(crowded(s.Crowded, s.Room) + "\n")
	}
	return b.String()
}

func (o Offer) String() string { return fmt.Sprintf("%s, at most %d at once", counts(o.Take), o.Most) }

func counts(n map[string]int) string {
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(n)) {
		parts = append(parts, fmt.Sprintf("%s=%d", k, n[k]))
	}
	return strings.Join(parts, ",")
}
