package engine

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/depot"
	"github.com/getstackit/trib/internal/engine/scheduler"
	"github.com/getstackit/trib/internal/protocol"
)

type CheckName = protocol.CheckName
type StageName = protocol.StageName

// Job carries either a check or a step through the shared scheduler.
// A zero policy is an ordinary check with a fresh checkout.
type Job struct {
	jobCommand
	policy jobPolicy
}

type jobCommand struct {
	scheduler.Priority
	Check           CheckName
	Command, Commit string
	Files, Env      []string
	Kind            StageName
	Began           time.Time
	// Since changes when what earlier runs left can't be trusted any more, on any machine.
	Since string
	// Limit is how long the command can run before that counts as a failure, if it isn't zero.
	Limit time.Duration
	// RunsOn is the adapter that has it run on another system, if that isn't up to workers.
	RunsOn string
	// Turn, if there is one, hears when a job that gives way to others or needs a worker gets
	// its turn, and when it has to wait again.
	Turn func(Turn)
	// Waits, if there is one, hears why no worker can take the job.
	Waits func(why string)
	// Hurry, if there is one, is closed when somebody starts to wait for a job that was aside.
	Hurry <-chan struct{}
	// Tape, if there is one, gets what the command prints while it runs.
	Tape                                *Tape
	packPrograms                        []string
	packToken, previousToken, blobToken string
	depotAddress, depotToken            string // only set for this invocation in runKept
	scratch                             string
	slot                                string // which of the jobs at once it is, on a worker
}

type jobPolicy interface{ jobPolicy() }

// CheckJob can share a checkout, retry, and collect test results.
type CheckJob struct {
	jobCommand
	checkPolicy
}

type checkPolicy struct {
	previous string // last successful incremental cache, if any
	Packs    []string
	NoDepot  bool
	Secrets  []string
	Keep     bool // may start from a previous checkout
	Once     bool // accept a failure in a reused checkout
	Forget   bool // invalidate previous checkouts before starting
	Tests    string
	Muted    []string
	// Sure has a job that failed run again from nothing, whatever it began with, so that a
	// fluke doesn't count.
	Sure bool
	// Doubt, if there is one, hears what the job printed when it failed, before it runs
	// again from nothing.
	Doubt      func(output []byte, took time.Duration)
	comparison bool          // this job runs the version below the staged tree
	attempts   *LocalRetries // private to this commit check
}

// StepJob has effects outside its checkout. Only steps leave values for other jobs. They cannot opt into check retries.
type StepJob struct {
	jobCommand
	stepPolicy
}

type stepPolicy struct {
	Stage          string // destination, if known. Kind is the worker lane for all steps.
	Secrets, Gives []string
	Asks           bool // a repeated question does not justify scaling up
}

func (checkPolicy) jobPolicy() {}
func (stepPolicy) jobPolicy()  {}

func (j CheckJob) scheduled() Job { return Job{j.jobCommand, j.checkPolicy} }
func (j StepJob) scheduled() Job  { return Job{j.jobCommand, j.stepPolicy} }

func (j Job) step() (StepJob, bool) {
	p, ok := j.policy.(stepPolicy)
	if !ok {
		return StepJob{}, false
	}
	return StepJob{j.jobCommand, p}, true
}

func (j Job) isStep() bool {
	_, ok := j.policy.(stepPolicy)
	return ok
}

func (j Job) check() (CheckJob, bool) {
	p, ok := j.policy.(checkPolicy)
	if !ok && j.policy != nil {
		return CheckJob{}, false
	}
	return CheckJob{j.jobCommand, p}, true
}

// Turn says that a job runs now, or that it has to wait again.
type Turn struct {
	On      Platform
	Running bool
	// Why has what took it from where it ran, if it did, and Worker who had it, if that was one.
	Why, Worker string
}

// A backend error means no answer. With a nil error the zero outcome
// is a failure, as it was for a worker that sent no pass flag.
type jobOutcome uint8

const (
	jobFailed jobOutcome = iota
	jobPassed
	jobFailedTwice // also failed in a fresh checkout
)

func outcomeOf(passed bool) jobOutcome {
	if passed {
		return jobPassed
	}
	return jobFailed
}

func (r Result) Passed() bool { return r.outcome == jobPassed }

// Result is the answer to a job, and where the time went.
type Result struct {
	timings []phaseTiming // worker diagnostics only

	// The pool fills these in locally to match watcher logs to the worker's attempt.
	joined bool // this group waited for an existing execution
	worker string
	jobID  string
	on     Platform // the machine that it ran on, if that is known

	outcome jobOutcome
	Late    time.Duration // when it was stopped, if it failed by going on for too long
	First   string        // the end of what it printed when it failed, if it then passed from nothing
	Note    string        // anything odd about how the answer came about
	Queue   time.Duration // waiting for somewhere to run
	Setup   time.Duration // preparing the files
	Tests   *Tests        `json:",omitempty"` // what its test reports say, if it has any
	// Before is what they said when it failed, if it then ran again from nothing.
	Before   *Tests        `json:",omitempty"`
	FirstRun time.Duration `json:",omitempty"` // the first attempt's share of Run
	// Muted has the IDs of tests that failed, if it only passed because those are muted. The
	// machine that ran the job never says so.
	Muted []string        `json:"-"`
	Run   time.Duration   // the command itself
	Depot []DepotActivity `json:"depot,omitempty"`
	// Memory is the most it needed at once. If it ran twice, that is over both runs.
	Memory Memory `json:",omitempty"`
	// Given has the values that a step left for others.
	Given map[string]string `json:",omitempty"`
}

// Backend runs jobs somewhere. Run blocks until the job ends, writes the
// command's output to out as it arrives, and stops early if ctx is cancelled.
// An error means the backend couldn't get an answer, which is not the same as
// the check failing. It is an *Untold if the check said so itself.
type Backend interface {
	Run(ctx context.Context, job Job, out io.Writer) (Result, error)
}

// Local runs each job on this machine, in a checkout that no other job is using.
type Local struct {
	project string
	policy  secretPolicy
	budget  *checkBudget
	repo    Repo
	slots   chan struct{}
	trees   *sync.Mutex // git can't add a checkout while it removes the last one
	as      *account    // who checks run as, or nil for the current user
	// with is a command that gives checks this machine's tools, and gets their shell as its
	// arguments. It is about the machine and not the check, so no evidence has it.
	with       []string
	packRunner string
	// Disposable test repositories can supply the files and index of an
	// empty checkout. A reused checkout always goes through Git.
	populate func(dir, admin, commit string) (bool, error)
	// numbers tells the jobs of a worker apart. Each then also has its own directory for
	// temporary files, because one that another job fills or cleans would be shared state.
	numbers *slotNumbers
	group   workerGroup
	first   *demand // counts the jobs here, for those that give way to them
	decides bool    // whether what passes here is what counts, and so where that has to be
}

func newLocal(repo Repo, parallel int) *Local {
	return &Local{repo: repo, slots: make(chan struct{}, parallel), trees: new(sync.Mutex), first: newDemand()}
}

// apart returns a backend that runs as many jobs as this one does, without
// competing with it for a slot. Other kinds of backend are shared.
func apart(b Backend) Backend {
	l, ok := b.(*Local)
	if !ok {
		return b
	}
	other := *l
	other.slots, other.first = make(chan struct{}, cap(l.slots)), nil
	return &other
}

// account is a user to run checks as. Checks run whatever has been committed, so
// this keeps them away from the credentials trib pushes with. It needs root.
type account struct {
	name, home string
	uid, gid   int
}

func lookupAccount(name string) (*account, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return nil, err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return nil, err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return nil, err
	}
	return &account{u.Username, u.HomeDir, uid, gid}, nil
}

// give hands a directory over to the account. The directory itself goes last:
// until then nothing else running as the account can get in and swap a file for
// a link to something it shouldn't own.
func (a *account) give(dir string) error {
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		return os.Lchown(path, a.uid, a.gid)
	})
	if err != nil {
		return err
	}
	return os.Lchown(dir, a.uid, a.gid)
}

func (l *Local) Run(ctx context.Context, job Job, out io.Writer) (Result, error) {
	return l.run(ctx, job, out, false)
}

// A speculative run only takes an idle slot. It never queues behind required work.
func (l *Local) run(ctx context.Context, job Job, out io.Writer, spare bool) (res Result, err error) {
	if job.RunsOn != "" {
		return res, fmt.Errorf("%s requires the %s worker through trib watch -workers", job.Check, job.RunsOn)
	}
	if l.first != nil {
		defer l.first.add()()
	}
	res.on = thisPlatform
	start := time.Now()
	if spare {
		select {
		case l.slots <- struct{}{}:
		default:
			return res, errBusy
		}
	} else {
		select {
		case l.slots <- struct{}{}:
		case <-ctx.Done():
			return res, ctx.Err()
		}
	}
	defer func() { <-l.slots }()
	if l.budget != nil {
		var slot *os.File
		if spare {
			slot, err = l.budget.spareSlot()
		} else {
			slot, err = l.budget.acquire(ctx)
		}
		if err != nil {
			return res, err
		}
		defer slot.Close()
		job.scratch, err = l.budget.scratch(slot)
		if err != nil {
			return res, err
		}
		defer os.RemoveAll(job.scratch)
		if err := l.budget.space(l.repo.Dir, l.budget.dir, job.scratch); err != nil {
			return res, err
		}
	}
	res.Queue = time.Since(start)
	if l.numbers != nil {
		n := l.numbers.take()
		defer l.numbers.back(n)
		job.slot = fmt.Sprint(n)
	}

	check, ok := job.check()
	if !ok {
		err = l.runClean(ctx, job, out, &res)
		return res, err
	}
	return l.runCheck(ctx, check, out, res)
}

func (l *Local) runCheck(ctx context.Context, job CheckJob, out io.Writer, res Result) (Result, error) {
	if job.Forget {
		if err := l.forget(job.Check); err != nil {
			return res, err
		}
	}
	if !job.Sure {
		err := l.runOnce(ctx, job, out, &res)
		return res, err
	}
	var first bytes.Buffer
	if err := l.runOnce(ctx, job, &first, &res); err != nil || res.outcome != jobFailed || job.tolerates(res) {
		first.WriteTo(out)
		return res, err
	}
	if res.Late > 0 {
		fmt.Fprintf(&first, "stopped after %s\n", round(res.Late))
		res.Late = 0
	}
	res.Before, res.FirstRun = res.Tests, res.Run
	if job.Doubt != nil {
		job.Doubt(first.Bytes(), res.Run)
	}
	if err := l.runClean(ctx, job.scheduled(), out, &res); err != nil {
		return res, err
	}
	if res.Passed() {
		res.Note = "failed, and passed when it ran again on the same files"
		res.First = cmp.Or(tail(first.String()), "It printed nothing.")
	} else {
		res.outcome = jobFailedTwice
	}
	return res, nil
}

// tolerates says that only muted tests failed, so that running it again tells nothing new.
func (j CheckJob) tolerates(res Result) bool {
	_, only := onlyMuted(string(j.Check), res, j.Muted)
	return only
}

// runOnce runs a job where it left off, if it may, and otherwise from nothing.
func (l *Local) runOnce(ctx context.Context, job CheckJob, out io.Writer, res *Result) error {
	if job.Keep && len(job.Secrets) == 0 {
		start := time.Now()
		k, err := l.keep(ctx, job)
		res.Setup = time.Since(start)
		if err == nil {
			return l.runKept(ctx, job, k, out, res)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		res.Note = fmt.Sprintf("couldn't keep its checkout, so it started from nothing: %v", err)
	}
	return l.runClean(ctx, job.scheduled(), out, res)
}

// runKept runs a job in a kept checkout. What earlier runs left there could be what
// makes it fail, so a failure only counts if it also fails without that.
func (l *Local) runKept(ctx context.Context, job CheckJob, k *kept, out io.Writer, res *Result) error {
	reusable := false
	defer func() { k.release(reusable) }()
	var output bytes.Buffer
	attempt := job.scheduled()
	attempt.configureDepot(l, job)
	if err := l.check(ctx, attempt, k.dir, k.temp(), &output, res); err != nil {
		if untold(err) != nil {
			reusable = true // that is about something else than the files
			output.WriteTo(out)
		}
		return err
	}
	if res.Passed() || (k.fresh && attempt.depotAddress == "") || job.Once || res.Late > 0 || job.tolerates(*res) {
		reusable = res.Late == 0 // trying again takes long, so whoever waits decides about that
		_, err := out.Write(output.Bytes())
		return err
	}
	res.Before, res.FirstRun = res.Tests, res.Run
	if job.Doubt != nil {
		job.Doubt(output.Bytes(), res.Run)
	}
	if err := l.runClean(ctx, job.scheduled(), out, res); err != nil {
		return err
	}
	if res.Passed() {
		res.Note = "failed with files kept from earlier runs, and passed without them"
		res.First = cmp.Or(tail(output.String()), "It printed nothing.")
	} else {
		reusable = true
		res.outcome = jobFailedTwice
	}
	return nil
}

// runClean runs a job in a new checkout, and removes it afterwards.
func (l *Local) runClean(ctx context.Context, job Job, out io.Writer, res *Result) error {
	start := time.Now()
	tmp, err := os.MkdirTemp(job.scratch, "trib-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dir := filepath.Join(tmp, "src-"+filepath.Base(tmp))
	remove, err := l.checkout(ctx, dir, job.Commit)
	if err != nil {
		return err
	}
	defer remove()
	temp := filepath.Join(tmp, "tmp")
	if err := os.Mkdir(temp, 0o700); err != nil {
		return err
	}
	if l.as != nil {
		if err := l.as.give(tmp); err != nil {
			return err
		}
	}
	res.Setup += time.Since(start)
	return l.check(ctx, job, dir, temp, out, res)
}

// check runs a job's command in a checkout. It adds to the time in res, so that a
// job that has to run twice says how long it really took.
func (l *Local) check(ctx context.Context, job Job, dir, temp string, out io.Writer, res *Result) error {
	with := l.with
	// mise run already loads the checkout's environment and installs its tools.
	// Keep custom wrappers, which can do more than supply the toolchain.
	if config.RunsMise(job.Command) && slices.Equal(with, []string{"mise", "exec", "--"}) {
		with = nil
	}
	shell := append(slices.Clone(with), "sh", "-c", job.Command)
	if len(job.packPrograms) > 0 {
		shell = append(append(slices.Clone(with), l.packRunner, depot.Runner, job.Command), job.packPrograms...)
	}
	limited, late := ctx, false
	if job.Limit > 0 {
		var done context.CancelFunc
		limited, done = context.WithTimeout(ctx, job.Limit)
		defer done()
	}
	if job.Tape != nil {
		job.Tape.begin()
		out = io.MultiWriter(out, job.Tape)
	}
	var said lastWords
	out = io.MultiWriter(out, &said)
	step, isStep := job.step()
	var secrets resolvedSecrets
	var err error
	if l.policy != nil {
		secrets, err = l.policy.resolve(limited, l.project, job)
	} else {
		secrets, err = secretEnv(limited, job)
	}
	if err != nil {
		return err
	}
	if job.depotToken != "" {
		secrets = append(secrets, "TRIB_DEPOT_TOKEN="+job.depotToken)
	}
	if job.packToken != "" {
		secrets = append(secrets, depot.PackToken+"="+job.packToken, depot.BlobToken+"="+job.blobToken)
		if job.previousToken != "" {
			secrets = append(secrets, depot.PreviousToken+"="+job.previousToken)
		}
	}
	hide := secrets.mask(out)
	if isStep || len(secrets) > 0 {
		out = hide
	}
	jobs := 0
	if l.numbers != nil && !isStep {
		slots := cap(l.slots)
		jobs = l.group.buildJobs(slots)
		_, prefix := checkCPUs(slots, jobs)
		if len(prefix) != 0 {
			shell = append(prefix, shell...)
		}
	}
	cmd := l.command(limited, dir, out, shell[0], shell[1:]...)
	stop := cmd.Cancel
	cmd.Cancel = func() error {
		if ctx.Err() != nil {
			return stop()
		}
		// Go and Java programs say what they were at when they get this.
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGQUIT)
		late = err == nil
		return err
	}
	if job.Env != nil {
		cmd.Env = onlyEnv(cmd.Env, job.Env)
	}
	if job.depotAddress != "" {
		defer l.checkReport(cmd, temp, depot.Report, func(r io.Reader) { res.Depot = depot.Read(r) })()
		cmd.Env = append(cmd.Env, "TRIB_DEPOT="+job.depotAddress)
	}
	if !job.Began.IsZero() {
		cmd.Env = append(cmd.Env, BeganVariable+"="+job.Began.UTC().Format(time.RFC3339))
	}
	if l.numbers != nil {
		cmd.Env = append(cmd.Env, SlotVariable+"="+job.slot, "TMPDIR="+temp)
		if !isStep {
			cmd.Env = buildEnv(cmd.Env, jobs)
			if check, ok := job.check(); ok && len(check.Secrets) == 0 {
				defer l.checkReport(cmd, temp, timingsVariable, func(r io.Reader) {
					res.timings = append(res.timings, readTimings(r)...)
				})()
			}
		}
	}
	if job.scratch != "" {
		dir, err := os.MkdirTemp(job.scratch, "tmp-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		cpus := min(2, runtime.GOMAXPROCS(0))
		cmd.Env = append(cmd.Env, "TMPDIR="+dir, "GOTMPDIR="+dir, "GOMAXPROCS="+strconv.Itoa(cpus))
	}
	given := filepath.Join(temp, "gives")
	cmd.Env = append(cmd.Env, secrets...)
	if isStep {
		cmd.Env = append(cmd.Env, givesVariable+"="+given)
	}
	check, _ := job.check()
	if len(check.Secrets) > 0 && check.Tests != "" {
		return errors.New("cannot collect test reports from a check with secrets")
	}
	res.Tests = nil
	if check.Tests != "" {
		if err := clearReports(dir, check.Tests); err != nil {
			return fmt.Errorf("clearing the test reports of %s: %w", job.Check, err)
		}
	}
	took, memory, err := finish(ctx, cmd)
	hide.flush()
	res.Run += took
	res.Memory = max(res.Memory, memory)
	if check.Tests != "" && ctx.Err() == nil {
		res.Tests = readReports(dir, check.Tests)
	}
	if check.attempts != nil && ctx.Err() == nil {
		var status *exec.ExitError
		if err == nil || (errors.As(err, &status) && status.ExitCode() != untoldStatus) {
			check.attempts.record(check.comparison, res.Tests, took, err == nil && !late, late, said)
		}
	}
	if late && ctx.Err() == nil {
		res.Late = max(took, job.Limit) // whatever it says after that
		return nil
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return err
	}
	if exit != nil && exit.ExitCode() == untoldStatus {
		return &Untold{Checks: []string{string(job.Check)}, Said: said.String()}
	}
	res.outcome = outcomeOf(err == nil)
	if isStep && res.Passed() {
		res.Given, err = hide.readGiven(given, step)
		return err
	}
	return nil
}

// command prepares a program to run as whoever runs the checks.
func (l *Local) command(ctx context.Context, dir string, out io.Writer, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, cleanEnv()
	cmd.Stdout, cmd.Stderr = out, out
	// Run in a process group, so cancelling reaches everything it started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if l.as != nil {
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(l.as.uid), Gid: uint32(l.as.gid)}
		cmd.Env = append(cmd.Env, "HOME="+l.as.home, "USER="+l.as.name, "LOGNAME="+l.as.name)
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// finish runs a command to its end and stops anything it left behind. The error is
// an *exec.ExitError if the command itself failed.
func finish(ctx context.Context, cmd *exec.Cmd) (took time.Duration, memory Memory, err error) {
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return 0, 0, err
	}
	watched := watchMemory(cmd.Process.Pid, cmd.SysProcAttr.Credential)
	err = cmd.Wait()
	memory = watched()
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	took = time.Since(start)
	if ctx.Err() != nil {
		return took, memory, ctx.Err()
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // it succeeded, but something held on to its output
	}
	return took, memory, err
}
