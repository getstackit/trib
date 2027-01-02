package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"miren.dev/proof/constrain"
)

// SlotVariable tells a check on a worker which of the jobs at once it is, from 0. Checks that
// need something that a machine has one of, such as a port, can pick theirs by it.
const SlotVariable = "TRIB_SLOT"

// BeganVariable tells a check when trib first asked what it answers. All tries have the same
// time, so a check that chooses what to test by the clock can go by this instead.
const BeganVariable = "TRIB_BEGAN"

// mostOutput is how much of what a job printed a worker sends, from the end.
const mostOutput = 4 << 20

// ParseTake reads how many jobs of each kind a worker takes, such as fast=4,soak=3.
func ParseTake(s string) (map[string]int, error) {
	return parseCounts(s, "-take", "stages and how many of their checks to run at once, such as fast=4,soak=3")
}

// ParseMostOf reads how many jobs of a project a worker runs at once, such as one=1,two=2.
func ParseMostOf(s string) (map[string]int, error) {
	return parseCounts(s, "-most-of", "projects and how many of their checks to run at once, such as one=1,two=2")
}

func parseCounts(s, flag, needs string) (map[string]int, error) {
	take := map[string]int{}
	for part := range strings.SplitSeq(s, ",") {
		kind, count, _ := strings.Cut(strings.TrimSpace(part), "=")
		n, err := strconv.Atoi(count)
		if kind == "" || err != nil || n < 1 {
			return nil, fmt.Errorf("%s needs %s, and not %q", flag, needs, part)
		}
		if take[kind] > 0 {
			return nil, fmt.Errorf("%s has %s twice", flag, kind)
		}
		take[kind] = n
	}
	return take, nil
}

// errNobody is why a job stops when trib watch doesn't want the answer any more.
var errNobody = errors.New("nobody waits for this any more")

// Sharing says what the projects on a worker may take of it.
type Sharing struct {
	MostOf map[string]int // how many jobs of a project at once, for those with a limit of their own
	Alone  []string       // projects whose jobs never run beside those of another one
}

// Work runs jobs for the trib watch at an address, or for all projects of a trib host. It takes no more once closing is cancelled,
// and returns when the ones it has are done. If ctx is cancelled, they stop. They share this
// machine's repository, and what their tools keep in their home directory.
func (t *Trib) Work(ctx, closing context.Context, watcher, password string, take map[string]int, most int, sharing Sharing) error {
	at, err := url.Parse(watcher)
	if err != nil || at.Host == "" || at.Scheme != "http" && at.Scheme != "https" {
		return fmt.Errorf("-for needs the address that trib watch hears workers on, such as http://watcher.internal:7338, and not %q", watcher)
	}
	local, ok := t.backend.(*Local)
	if !ok {
		return errors.New("a worker can't have workers")
	}
	local.policy, err = loadSecretPolicy()
	if err != nil {
		return err
	}
	local.slots = make(chan struct{}, most)
	local.numbers = &slotNumbers{}
	local.group = currentGroup()
	// A machine that starts again is another worker, so that trib watch knows that it was gone.
	host, _ := os.Hostname()
	w := &workshop{Trib: t, group: local.group, client: workClient, callFor: workCall, beat: workBeat, speak: workSpeak, password: password, base: strings.TrimSuffix(watcher, "/"),
		offer: Offer{Name: fmt.Sprintf("%s-%s", host, strings.ToLower(rand.Text()[:6])), Take: take, Most: most, On: thisPlatform, Steps: true, Secrets: local.policy.names(""), CheckSecrets: local.policy.checkNames("")}}
	if !w.offer.releaseOnly() {
		w.offer.Merge = mergeTools()
		if len(w.offer.Secrets) > 0 || local.policy.hasStepSecrets() {
			w.logger.Warn("Worker with release secrets also accepts checks", "event", "worker.mixed", linef("trib: this worker has release secrets and takes checks. Use -take release=1 to run only steps"))
		}
	}
	cpuMax := local.group.read("cpu.max")
	w.logger.Info("Worker started", "event", "worker.started", "worker", w.offer.Name,
		"logical_cpus", runtime.NumCPU(), "gomaxprocs", runtime.GOMAXPROCS(0), "cpu_max", cpuMax,
		"max_jobs", most, "take", take, "build_jobs_per_check", local.group.buildJobs(most),
		linef("worker %s: %d logical CPUs, GOMAXPROCS=%d, cpu.max=%q\nworking for %s, takes %s",
			w.offer.Name, runtime.NumCPU(), runtime.GOMAXPROCS(0), cpuMax, w.base, w.offer))
	bench := newBench(take, most)
	bench.mostOf, bench.alone = sharing.MostOf, map[string]bool{}
	for _, project := range sharing.Alone {
		bench.alone[project] = true
	}
	c := &crew{workshop: w, bench: bench, every: projectsEvery, at: map[string]context.CancelFunc{}}
	c.run(ctx, closing)
	return nil
}

// run asks for jobs and does them until ctx is cancelled, or only asks until closing is.
func (w *workshop) run(ctx, closing context.Context) {
	asking, stop := context.WithCancel(ctx)
	defer stop()
	defer context.AfterFunc(closing, stop)()
	defer w.jobs.Wait()
	wait := time.Second
	for {
		// If this machine is what is wrong, another one should get to try.
		pause(asking, w.rest())
		offer, changed := w.bench.offer(w)
		answered := make(chan error, 1)
		w.jobs.Go(func() {
			job, err := w.next(asking, offer)
			switch {
			case job == nil:
			case job.Question != nil:
				w.jobs.Go(func() { w.reply(ctx, job) })
			default:
				w.jobs.Go(func() { w.do(ctx, closing, job) })
			}
			answered <- err
		})
		var err error
		select {
		case err = <-answered:
		case <-changed:
			// There is more room or less, so it asks again. The other side then answers the
			// last call, and if that brings a job after all, it still runs.
		}
		if asking.Err() != nil {
			if ctx.Err() == nil {
				w.logger.Info("Finishing outstanding jobs", "event", "worker.draining", "worker", w.offer.Name,
					linef("takes no more work, and finishes what it has"))
			}
			return
		}
		if err != nil {
			w.logger.Warn("Can't get work", "event", "worker.retry", "worker", w.offer.Name, "error", err, "retry_ms", wait.Milliseconds(),
				linef("trib: can't get work: %v\nretrying in %s", err, wait))
			pause(asking, wait)
			wait = min(wait*2, 10*time.Second)
			continue
		}
		wait = time.Second
	}
}

type workshop struct {
	*Trib
	client   *http.Client
	base     string
	project  string // or empty if the other side has only one
	password string
	offer    Offer
	group    workerGroup
	beat     time.Duration // how often to say that a job goes on
	speak    time.Duration // how often to pass on what it printed
	callFor  time.Duration // how long to do that in one call
	jobs     sync.WaitGroup
	bench    *bench // nil if nobody else uses this machine

	mu      sync.Mutex
	running map[*SentJob]jobOverlap
	trouble time.Time // when this machine last couldn't run something
}

func _() {
	var w workshop
	constrain.GuardedBy(&w.running, &w.mu)
	constrain.GuardedBy(&w.trouble, &w.mu)
}

// workClient has no time limit, since a job has none.
var workClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (w *workshop) post(ctx context.Context, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.base+path, body)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("trib-work", w.password)
	return w.client.Do(req)
}

// next asks for a job, and waits for one. There is none if it returns nothing.
func (w *workshop) next(ctx context.Context, now Offer) (*SentJob, error) {
	now.WorkerMemory = w.group.memory()
	now.VisibleCPUs, _ = checkCPUs(now.Most, w.group.buildJobs(now.Most))
	offer, err := json.Marshal(now)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*nextWait)
	defer cancel()
	res, err := w.post(ctx, NextPath, bytes.NewReader(offer))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var job SentJob
		if err := json.NewDecoder(res.Body).Decode(&job); err != nil {
			return nil, err
		}
		// Enforce the offer here too, before starting a checkout or a merge tool.
		if now.releaseOnly() && (job.Question != nil || !now.trusted(job.execution())) {
			return nil, errors.New("release-only worker refused an assignment outside its offer")
		}
		return &job, nil
	}
	said, _ := io.ReadAll(io.LimitReader(res.Body, 200))
	return nil, fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(said)))
}

// call is one request that says how a job goes, while that happens.
type call struct {
	*json.Encoder
	news   *io.PipeWriter
	began  time.Time
	cancel context.CancelFunc
	over   chan struct{}
	heard  bool // the watcher took it all in, and wants to know the rest, if there is any
}

// tell starts to say how a job goes. It outlives a worker that is told to stop, which still
// says so. If the watcher ends it early, nobody wants the answer.
func (w *workshop) tell(id string, nobody func()) *call {
	ctx, cancel := context.WithCancel(context.Background())
	body, news := io.Pipe()
	c := &call{Encoder: json.NewEncoder(news), news: news, began: time.Now(), cancel: cancel, over: make(chan struct{})}
	go func() {
		defer close(c.over)
		defer cancel()
		res, err := w.post(ctx, JobPath+id, body)
		if err == nil {
			res.Body.Close()
			c.heard = res.StatusCode == http.StatusOK
		}
		if !c.heard {
			nobody()
		}
		body.CloseWithError(errNobody)
	}()
	return c
}

// end waits until the watcher has it all.
func (c *call) end() (heard bool) {
	c.news.Close()
	defer time.AfterFunc(workQuiet, c.cancel).Stop()
	<-c.over
	return c.heard
}

// do runs a job, and says how it goes. That takes one call after the other, because what is
// between the two machines can have a limit on how long one takes, or hold it back until the
// end.
func (w *workshop) do(leaving, closing context.Context, sent *SentJob) {
	job := sent.execution()
	logger := jobLogger(w.logger, job).With("worker", w.offer.Name, "job_id", sent.ID)
	finish := w.measure(sent, logger)
	defer finish()
	logger.Info("Job started", "event", "worker.job.started", linef("  run   %-12s on %s", job.Check, short(job.Commit)))
	ctx, stop := context.WithCancelCause(leaving)
	defer stop(nil)
	nobody := func() { stop(errNobody) }
	to := w.tell(sent.ID, nobody)
	word := newFloor()
	say := func(n workerEvent) {
		if !word.take() {
			return // a sign of life came too late, as the watcher has it all
		}
		defer word.give()
		if sent.Calls && time.Since(to.began) > w.callFor {
			to.Encode(moreReports{}.line())
			if !to.end() {
				return
			}
			to = w.tell(sent.ID, nobody)
		}
		to.Encode(n.line())
	}
	beating, still := context.WithCancel(context.Background())
	defer still()
	var printed printer
	if sent.Prints {
		job.Tape = &printed.Tape
	}
	go func() {
		say(heartbeat{})
		said := time.Now()
		for {
			pause(beating, min(w.beat, cmp.Or(w.speak, w.beat)))
			if beating.Err() != nil {
				return
			}
			printed.pass(say)
			if time.Since(said) >= w.beat {
				say(heartbeat{closing: closing.Err() != nil})
				said = time.Now()
			}
		}
	}()

	lane, _ := w.offer.lane(StageName(job.Kind))
	patience := w.beat
	if job.isStep() {
		patience = 0
	}
	if w.bench.begin(ctx, w, lane, patience) {
		defer w.bench.end(w, lane)
	} else if ctx.Err() == nil {
		still()
		logger.Info("Job sent back", "event", "worker.job.full", linef("  back  %-12s another project took its place", job.Check))
		say(workerFull{})
		word.close()
		to.end()
		return
	}

	if check, ok := job.check(); sent.Doubts && ok {
		check.Doubt = func(output []byte, took time.Duration) {
			say(jobRetry{output, took})
		}
		job = check.scheduled()
	}
	var output bytes.Buffer
	var res Result
	start := time.Now()
	err := w.get(ctx, sent)
	got := time.Since(start)
	if err == nil {
		res, err = w.backend.Run(ctx, job, &output)
	}
	still()
	printed.pass(say)
	switch {
	case errors.Is(context.Cause(ctx), errNobody):
		logger.Info("Job stopped", "event", "worker.job.stopped", "reason", errNobody.Error(),
			linef("  stop  %-12s %v", job.Check, errNobody))
	case leaving.Err() != nil:
		logger.Info("Job stopped", "event", "worker.job.stopped", "reason", "worker leaving")
		say(workerLeaving{})
	case err != nil:
		logger.Error("Couldn't run job", "event", "worker.job.error", "error", err, linef("couldn't run %s: %v", job.Check, err))
		w.mu.Lock()
		w.trouble = time.Now()
		w.mu.Unlock()
		say(jobError{cmp.Or(err.Error(), "worker failed"), untold(err)})
	default:
		res.Setup += got
		logCheckResult(logger, string(job.Check), res)
		all := output.Bytes()
		if cut := len(all) - mostOutput; cut > 0 {
			all = append(leftOut(cut), all[cut:]...)
		}
		say(jobFinished{res, all})
	}
	word.close()
	to.end()
}

// floor lets one speak at a time, and nobody once it is closed.
type floor struct{ taken, closed chan struct{} }

func newFloor() floor { return floor{make(chan struct{}, 1), make(chan struct{})} }

func (f floor) take() bool {
	select {
	case f.taken <- struct{}{}:
		return true
	case <-f.closed:
		return false
	}
}

func (f floor) give() { <-f.taken }

// close waits until whoever speaks is done.
func (f floor) close() {
	f.taken <- struct{}{}
	close(f.closed)
}

// printer passes on what a job prints while it runs.
type printer struct {
	Tape
	mu sync.Mutex
	at int64 // how much it has passed on
}

// pass says what is new, if anything is.
func (p *printer) pass(say func(workerEvent)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	text, from, to, _ := p.Since(p.at)
	if text == "" {
		return
	}
	news := []byte(text)
	if from > p.at {
		news = append(leftOut(int(from-p.at)), news...)
	}
	p.at = to
	say(jobOutput(news))
}

func leftOut(n int) []byte { return fmt.Appendf(nil, "(%d bytes left out)\n", n) }

// rest is how long to leave the work to others, after this machine couldn't run something.
func (w *workshop) rest() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.trouble.IsZero() {
		return 0
	}
	return 5*time.Second - time.Since(w.trouble)
}

// get makes sure that this machine has the commit of a job.
func (w *workshop) get(ctx context.Context, sent *SentJob) error {
	has := func() bool {
		_, err := w.repo.run("cat-file", "-e", sent.Job.Commit+"^{commit}")
		return err == nil
	}
	if has() {
		return nil
	}
	defer w.repo.lockRefs()()
	if has() {
		return nil // another job was after the same one
	}
	// If nobody waits for the job any more, this still goes on. Git leaves its locks behind
	// when it is killed, and then no later fetch here could update those refs.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute) // the first time, that is everything
	defer cancel()
	// The password goes along in the environment, where checks that run as somebody else
	// can't see it, and it isn't sent on to another address.
	at := w.base + GitPath
	login := base64.StdEncoding.EncodeToString([]byte("trib-work:" + w.password))
	env := []string{"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=http." + at + ".extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + login,
		"GIT_CONFIG_KEY_1=http.followRedirects", "GIT_CONFIG_VALUE_1=false",
		"GIT_TERMINAL_PROMPT=0"}
	// Checks may look at the branch and the tags, so these come along as trib watch has them.
	own := "refs/remotes/" + remoteName + "/"
	_, err := w.repo.commands().RunEnv(ctx, env, "", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", at, sent.Job.Commit,
		"+"+own+"*:"+own+"*", "^"+own+"HEAD",
		"+refs/tags/confidence/*:refs/tags/confidence/*",
		"+refs/tags/env/*:refs/tags/env/*")
	if err != nil && has() {
		fmt.Fprintf(w.out, "got %s, but not all branches and tags: %v\n", short(sent.Job.Commit), err)
		return nil
	}
	return err
}

// slotNumbers gives each job that runs the smallest number that no other has.
type slotNumbers struct {
	mu   sync.Mutex
	used []bool
}

func _() {
	var n slotNumbers
	constrain.GuardedBy(&n.used, &n.mu)
}

func (n *slotNumbers) take() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	for i, used := range n.used {
		if !used {
			n.used[i] = true
			return i
		}
	}
	n.used = append(n.used, true)
	return len(n.used) - 1
}

func (n *slotNumbers) back(i int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.used[i] = false
}

type jobOverlap struct {
	peak   int
	since  time.Time // start of the current interval with at least one other assignment
	shared time.Duration
}

// measure counts overlapping assignments, including ones that are cancelled.
// cpu.stat is cumulative across the whole cgroup. A delta describes the
// worker during the job, and cannot be attributed to the check alone.
func (w *workshop) measure(sent *SentJob, logger *slog.Logger) func() {
	before := throttleTime(w.group.read("cpu.stat"))
	w.mu.Lock()
	start := time.Now()
	if w.running == nil {
		w.running = make(map[*SentJob]jobOverlap)
	}
	w.running[sent] = jobOverlap{peak: 1}
	if len(w.running) > 1 {
		for job, overlap := range w.running {
			overlap.peak = max(overlap.peak, len(w.running))
			if overlap.since.IsZero() {
				overlap.since = start
			}
			w.running[job] = overlap
		}
	}
	w.mu.Unlock()
	return func() {
		w.mu.Lock()
		end := time.Now()
		overlap := w.running[sent]
		delete(w.running, sent)
		if !overlap.since.IsZero() {
			overlap.shared += end.Sub(overlap.since)
		}
		if len(w.running) == 1 {
			for job, last := range w.running {
				last.shared += end.Sub(last.since)
				last.since = time.Time{}
				w.running[job] = last
			}
		}
		w.mu.Unlock()
		took := end.Sub(start)
		peak := overlap.peak
		throttle := ""
		if after := throttleTime(w.group.read("cpu.stat")); before >= 0 && after >= before {
			logger = logger.With("cgroup_throttled_ms", (after - before).Milliseconds())
			throttle = ", cgroup throttled " + (after - before).String()
		}
		memory := w.group.memory()
		if memory != (WorkerMemory{}) {
			logger = logger.With("worker_memory_at_end", memory)
		}
		logger.Info("Worker resources during job", "event", "worker.job.resources", "elapsed_ms", took.Milliseconds(), "peak_jobs", peak, "overlap_ms", overlap.shared.Milliseconds(),
			linef("  worker %s %s on %s: elapsed %s, peak jobs %d%s", w.offer.Name, sent.Job.Check, short(sent.Job.Commit), round(took), peak, throttle+memory.description()))
	}
}

func throttleTime(stat string) time.Duration {
	for line := range strings.SplitSeq(stat, "\n") {
		if value, ok := strings.CutPrefix(line, "throttled_usec "); ok {
			if n, err := strconv.ParseInt(value, 10, 64); err == nil && n >= 0 {
				return time.Duration(n) * time.Microsecond
			}
		}
	}
	return -1
}
