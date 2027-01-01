package engine

import (
	"bytes"
	"context"
	"fmt"
	"sync"

	"github.com/getstackit/trib/internal/engine/scheduler"
)

// runningChecks shares jobs only while ordinary groups are waiting for them.
type runningChecks struct {
	mu   sync.Mutex
	jobs map[checkExecution]*runningCheck
}

// Evidence identifies equivalent file contents. A job can also see its Git commit,
// worker environment and checkout mode, so use the actual job for sharing.
type checkExecution struct {
	packs                                string
	noDepot                              bool
	priority                             scheduler.Priority
	check                                CheckName
	kind                                 StageName
	commit, command, files, env, secrets string
	since, runsOn                        string
	keep, once, restrictedEnv            bool
}

func executionOf(job CheckJob) checkExecution {
	return checkExecution{packs: fmt.Sprintf("%q", job.Packs), noDepot: job.NoDepot,
		priority: job.Priority, check: job.Check, kind: job.Kind,
		commit: job.Commit, command: job.Command, files: fmt.Sprintf("%q", job.Files),
		secrets: fmt.Sprintf("%q", job.Secrets), env: fmt.Sprintf("%q", job.Env), restrictedEnv: job.Env != nil,
		runsOn: job.RunsOn, since: job.Since, keep: job.Keep, once: job.Once,
	}
}

type runningCheck struct {
	stop      context.CancelFunc
	submitted chan struct{}
	done      chan struct{}
	turn      Turn // the last one
	waiters   map[*checkWaiter]struct{}
	output    bytes.Buffer
	result    Result
	err       error
}

type checkWaiter struct{ turn func(Turn) }

func (r *runningChecks) run(ctx context.Context, backend Backend, queue queuedBackend, job CheckJob, output *bytes.Buffer, queued chan struct{}) (Result, error) {
	if err := ctx.Err(); err != nil {
		if queued != nil {
			close(queued)
		}
		return Result{}, err
	}

	key := executionOf(job)
	waiter := &checkWaiter{turn: job.Turn}
	r.mu.Lock()
	current := r.jobs[key]
	joined := current != nil
	if current == nil {
		// Each caller can leave independently. The last one stops the job.
		run, cancel := context.WithCancel(context.WithoutCancel(ctx))
		current = &runningCheck{
			stop: cancel, done: make(chan struct{}), waiters: make(map[*checkWaiter]struct{}),
		}
		if queued != nil {
			current.submitted = make(chan struct{})
		}
		if r.jobs == nil {
			r.jobs = make(map[checkExecution]*runningCheck)
		}
		r.jobs[key] = current
		job.Turn = func(turn Turn) {
			r.mu.Lock()
			defer r.mu.Unlock()
			current.turn = turn
			for notify := range current.waiters {
				notify.turn(turn)
			}
		}
		go func() {
			defer cancel()
			if current.submitted != nil {
				current.result, current.err = queue.runQueued(run, job.scheduled(), &current.output, current.submitted)
			} else {
				current.result, current.err = backend.Run(run, job.scheduled(), &current.output)
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.jobs[key] == current {
				delete(r.jobs, key)
			}
			close(current.done)
		}()
	} else if current.turn.Running {
		waiter.turn(current.turn)
	}
	current.waiters[waiter] = struct{}{}
	r.mu.Unlock()

	if queued != nil {
		select {
		case <-current.submitted:
		case <-current.done:
		case <-ctx.Done():
		}
		close(queued)
	}

	select {
	case <-current.done:
	case <-ctx.Done():
	}
	r.mu.Lock()
	delete(current.waiters, waiter)
	last := len(current.waiters) == 0 && r.jobs[key] == current
	if last {
		delete(r.jobs, key)
		current.stop()
	}
	r.mu.Unlock()
	if last {
		<-current.done
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	output.Write(current.output.Bytes())
	res := current.result
	res.joined = joined
	return res, current.err
}
