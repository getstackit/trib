package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/adapterexec"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

const (
	// leastBuild is the least time that a check gets by itself if another system runs it.
	leastBuild = 30 * time.Minute
	// buildSlack is what an adapter gets on top of the check's own time, to find a machine there
	// and get that ready. buildAlways is for checks that have no limit yet.
	buildSlack  = 15 * time.Minute
	buildAlways = time.Hour
	// buildStop is how long an adapter has to stop what it started.
	buildStop = 15 * time.Second
	// buildRest is how long workers run everything after an adapter had no answer. Otherwise each
	// check would find out again that the other system is down.
	buildRest = 5 * time.Minute
	// buildRefs is how long what an earlier trib watch pushed can stay.
	buildRefs = 6 * time.Hour
)

// builds is what the pool knows about the other systems that run checks.
type builds struct {
	target string // the branch that trib watches

	mu    sync.Mutex
	rest  map[string]time.Time // until when workers do it, by adapter
	sweep sync.Once
}

// build has another system run a check, if trib.yaml says so. It isn't answered if that has no
// answer. Then workers run the check, so what lands never depends on the other system.
func (p *Pool) build(ctx context.Context, job CheckJob, out io.Writer) (res Result, answered bool, err error) {
	p.builds.mu.Lock()
	resting := time.Now().Before(p.builds.rest[job.Builds])
	p.builds.mu.Unlock()
	if resting {
		return res, false, nil
	}
	p.builds.sweep.Do(func() { p.sweepBuilds(ctx) })
	if job.Turn != nil {
		job.Turn(Turn{Running: true, Worker: job.Builds})
	}
	var output bytes.Buffer
	err = p.buildTwice(ctx, job, &output, &res)
	switch {
	case ctx.Err() != nil:
		return res, true, ctx.Err()
	case err != nil && untold(err) == nil:
		fmt.Fprintf(p.out, "workers run %s, because %s has no answer: %v\n", job.Check, job.Builds, err)
		p.builds.mu.Lock()
		if p.builds.rest == nil {
			p.builds.rest = map[string]time.Time{}
		}
		p.builds.rest[job.Builds] = time.Now().Add(buildRest)
		p.builds.mu.Unlock()
		if job.Turn != nil {
			job.Turn(Turn{Worker: job.Builds, Why: job.Builds + " had no answer, so workers run it"})
		}
		return Result{}, false, nil
	}
	if _, failed := output.WriteTo(out); failed != nil {
		return res, true, failed
	}
	return res, true, err
}

// buildTwice also runs a check that failed again, if a fluke mustn't count, as Local does.
func (p *Pool) buildTwice(ctx context.Context, job CheckJob, out *bytes.Buffer, res *Result) error {
	fresh := !job.Keep || job.Forget
	if err := p.buildOnce(ctx, job, fresh, out, res); err != nil || !job.Sure || res.outcome != jobFailed {
		return err
	}
	first := bytes.Clone(out.Bytes())
	if res.Late > 0 {
		first = fmt.Appendf(first, "stopped after %s\n", round(res.Late))
		res.Late = 0
	}
	res.FirstRun = res.Run
	if job.Doubt != nil {
		job.Doubt(first, res.Run)
	}
	out.Reset()
	if err := p.buildOnce(ctx, job, true, out, res); err != nil {
		return err
	}
	if res.Passed() {
		res.Note = "failed, and passed when it ran again on the same files"
		res.First = cmp.Or(tail(string(first)), "It printed nothing.")
	} else {
		res.outcome = jobFailedTwice
	}
	return nil
}

// buildOnce asks an adapter to run a check, and adds to the times in res.
func (p *Pool) buildOnce(ctx context.Context, job CheckJob, fresh bool, out io.Writer, res *Result) error {
	// It may be a merge that is on no branch, so the other system can't have it yet.
	ref := git.Ref(fmt.Sprintf("%s%d-%s", protocol.Builds, time.Now().Unix(), strings.ToLower(rand.Text()[:8])))
	if err := p.repo.commands().Push(ctx, remoteName, git.Transaction{git.Update(ref, "", job.Commit)}); err != nil {
		return fmt.Errorf("pushing what it checks: %w", err)
	}
	defer func() {
		done, cancel := context.WithTimeout(context.WithoutCancel(ctx), adapterTimeout)
		defer cancel()
		if err := p.repo.commands().Push(done, remoteName, git.Transaction{git.Delete(ref, job.Commit)}); err != nil {
			fmt.Fprintf(p.out, "couldn't remove %s, which can go: %v\n", ref, err)
		}
	}()
	within := buildAlways
	if job.Limit > 0 {
		within = job.Limit + buildSlack
	}
	q := adapter.BuildRequest{
		Version: adapter.Version, Ask: "build", Remote: remoteName, Target: p.builds.target,
		Check: string(job.Check), Commit: job.Commit, Ref: ref.String(), Command: job.Command, Fresh: fresh,
		Limit: job.Limit.Seconds(), Within: within.Seconds(),
	}
	if !job.Began.IsZero() {
		q.Began = job.Began.UTC().Format(time.RFC3339)
	}
	job.Tape.begin()
	var said lastWords
	var a adapter.BuildAnswer
	program := "trib-builds-" + job.Builds
	err := adapterexec.Ask(program, q, &a, func(input []byte) ([]byte, error) {
		return p.repo.runBuild(ctx, within, program, input, io.MultiWriter(out, job.Tape, &said))
	})
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && said.String() != "" {
			return errors.New(said.String())
		}
		return err
	}
	seconds := func(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
	took := seconds(a.Seconds)
	res.worker, res.on = job.Builds, Platform(a.On)
	res.Queue += seconds(a.Queue)
	res.Setup += seconds(a.Setup)
	res.Run += took
	if a.Untold {
		return &Untold{Checks: []string{string(job.Check)}, Said: said.String()}
	}
	res.outcome = outcomeOf(a.Passed)
	if a.Late {
		res.Late = max(took, job.Limit, time.Second)
	}
	return nil
}

// runBuild is runAdapter for one that runs for as long as a check does. Its standard error is
// the check's output, and it gets the time to stop what it started elsewhere.
func (r Repo) runBuild(ctx context.Context, limit time.Duration, program string, input []byte, log io.Writer) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(limited, program)
	cmd.Dir, cmd.Env = r.Dir, append(cleanEnv(), adapterEnv()...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = buildStop
	var answer bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(input), &answer, log
	err := runProgram(cmd)
	switch {
	case err == nil:
		return answer.Bytes(), nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case limited.Err() != nil:
		return nil, fmt.Errorf("%s didn't answer within %s", program, limit)
	case errors.Is(err, exec.ErrNotFound):
		return nil, fmt.Errorf("%s %w", program, errNotInstalled)
	}
	return nil, fmt.Errorf("%s: %w", program, err)
}

// sweepBuilds removes what a trib watch left on the remote that was killed. The names say when
// that was. Others may be in use by one that is just stopping.
func (p *Pool) sweepBuilds(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, adapterTimeout)
	defer cancel()
	listed, err := p.repo.commands().Remote(ctx, "ls-remote", "--refs", remoteName, protocol.Builds+"*")
	if err != nil {
		return // pushing to there says what is wrong
	}
	var old git.Transaction
	for line := range strings.Lines(listed) {
		id, ref, _ := strings.Cut(strings.TrimSpace(line), "\t")
		at, _, _ := strings.Cut(strings.TrimPrefix(ref, protocol.Builds), "-")
		if began, err := strconv.ParseInt(at, 10, 64); err == nil && time.Since(time.Unix(began, 0)) > buildRefs {
			old = append(old, git.Delete(git.Ref(ref), id))
		}
	}
	if len(old) == 0 {
		return
	}
	if err := p.repo.commands().Push(ctx, remoteName, old); err != nil {
		fmt.Fprintf(p.out, "couldn't remove what an earlier trib watch pushed for checks elsewhere: %v\n", err)
	}
}
