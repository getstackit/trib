package engine

import (
	"context"
	"fmt"
	"time"
)

// A worker sends one event per line. Only the wire format uses flags.
type workerEvent interface{ line() jobNews }

type heartbeat struct{ closing bool }
type jobOutput []byte
type jobRetry struct {
	output []byte
	took   time.Duration
}
type jobFinished struct {
	result Result
	output []byte
}
type jobError struct {
	message string
	untold  *Untold
}
type workerFull struct{}
type workerLeaving struct{}
type moreReports struct{}

func (h heartbeat) line() jobNews { return jobNews{Closing: h.closing} }
func (o jobOutput) line() jobNews { return jobNews{Printed: o} }
func (r jobRetry) line() jobNews {
	// Even a silent failure must send "doubt":"" which is what says that it runs again.
	output := r.output
	if output == nil {
		output = []byte{}
	}
	return jobNews{Doubt: output, Took: r.took}
}
func (f jobFinished) line() jobNews { return jobNews{Result: &f.result, Output: f.output} }
func (e jobError) line() jobNews    { return jobNews{Error: e.message, Untold: e.untold} }
func (workerFull) line() jobNews    { return jobNews{Leaves: true, Full: true} }
func (workerLeaving) line() jobNews { return jobNews{Leaves: true} }
func (moreReports) line() jobNews   { return jobNews{More: true} }

type jobNews struct {
	Doubt  []byte        `json:"doubt,omitzero"` // it failed, and runs again from nothing
	Took   time.Duration `json:"took,omitempty"`
	Result *Result       `json:"result,omitempty"`
	Output []byte        `json:"output,omitempty"`
	Error  string        `json:"error,omitempty"` // it couldn't be run
	// Untold is there besides Error if the check said itself that it couldn't tell. An older
	// watcher takes that for a worker that couldn't run it, which comes to about the same.
	Untold *Untold `json:"untold,omitempty"`
	Leaves bool    `json:"leaves,omitempty"`
	// Full is there besides Leaves if the job never started, because another project's was faster.
	Full bool `json:"full,omitempty"`
	// Closing says that the worker takes no more jobs. This one goes on.
	Closing bool `json:"closing,omitempty"`
	// Printed is what came out of the command since the last one of these.
	Printed []byte `json:"printed,omitempty"`
	// More ends this call. The rest comes in another one.
	More bool `json:"more,omitempty"`
}

// event accepts the fields that come along with another, but
// never lets field order choose between two conflicting answers.
func (n jobNews) event() workerEvent {
	if n.Full && !n.Leaves || n.Untold != nil && n.Error == "" || n.Took != 0 && n.Doubt == nil || n.Output != nil && n.Result == nil {
		return nil
	}
	var event workerEvent
	count := 0
	add := func(e workerEvent) { event = e; count++ }
	if n.More {
		add(moreReports{})
	}
	if n.Printed != nil {
		add(jobOutput(n.Printed))
	}
	if n.Closing {
		add(heartbeat{closing: true})
	}
	if n.Doubt != nil {
		add(jobRetry{n.Doubt, n.Took})
	}
	if n.Full {
		add(workerFull{})
	} else if n.Leaves {
		add(workerLeaving{})
	}
	if n.Error != "" {
		add(jobError{n.Error, n.Untold})
	}
	if n.Result != nil {
		add(jobFinished{*n.Result, n.Output})
	}
	switch count {
	case 0:
		return heartbeat{}
	case 1:
		return event
	default:
		return nil
	}
}

// beginReport transfers the timeout from the assignment timer to the
// active call. A nil cancel means this attempt is already gone or reporting.
func (p *Pool) beginReport(id attemptID) (context.Context, context.CancelFunc) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.running[id]
	if t == nil || !t.silent.Stop() {
		return nil, nil
	}
	ctx, cancel := context.WithCancel(t.ctx)
	t.stop = cancel
	return ctx, cancel
}

// report accepts one line from the worker and says whether the call is over.
// Preemption can reassign the job between reading a line and acting on it.
func (p *Pool) report(id attemptID, event workerEvent) (done bool) {
	p.mu.Lock()
	t := p.running[id]
	if t == nil {
		p.mu.Unlock()
		return true
	}
	t.worker.seen = time.Now()
	// A worker may have another call open for work when it stops.
	closeWorker := func() {
		if !t.worker.closing {
			t.worker.closing = true
			p.tell()
		}
	}
	check, isCheck := t.job.check()
	if retry, ok := event.(jobRetry); ok {
		p.mu.Unlock()
		if isCheck && check.Doubt != nil {
			check.Doubt(retry.output, retry.took)
		}
		return false
	}
	defer p.mu.Unlock()
	switch news := event.(type) {
	case heartbeat:
		if news.closing {
			closeWorker()
		}
		return false
	case jobOutput:
		t.job.Tape.Write(news)
		return false
	case moreReports:
		t.stop = nil
		t.silent = time.AfterFunc(p.quiet, func() { p.lose(id, true, "it went quiet") })
	case workerFull:
		p.again(t, "another project's work was there first")
	case workerLeaving:
		closeWorker()
		p.retry(t, false, "it is stopping")
	case jobError:
		t.errs++
		if t.errs < mostErrors && isCheck {
			p.retry(t, false, "it couldn't run it: "+news.message)
		} else {
			name := t.worker.Name
			p.free(t)
			err := fmt.Errorf("on worker %s: %s", name, news.message)
			if news.untold != nil {
				err = news.untold
			}
			t.ended <- outcome{err: err}
		}
	case jobFinished:
		res := news.result
		res.worker, res.jobID, res.on = t.worker.Name, string(id), t.worker.On
		// A concurrent clean retry may already have invalidated this assignment.
		if isCheck && res.Passed() && res.FirstRun == 0 && check.Since == p.since[check.Check] &&
			canUseDepot(true, check.Keep, check.Forget, check.NoDepot, len(check.Secrets) != 0) {
			for _, a := range res.Depot {
				if a.Incremental && !a.Local && a.Pack != "" && (a.Result == "hit" || a.Result == "miss") {
					p.seeds[check.Check] = check.Commit
					break
				}
			}
		}
		t.worker.finished(t, res)
		p.free(t)
		t.ended <- outcome{res: res, output: news.output}
	default:
		return false
	}
	return true
}
