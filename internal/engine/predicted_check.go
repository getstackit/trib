package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"
)

// Only an actual pass writes Trib-Evidence. This separate observation
// also accounts for time spent on misses and unsuccessful attempts.
const predictedTrailer = "Trib-Predicted"

type predictedCheck struct {
	cancel context.CancelFunc
	done   chan predictionResult
}

// watch starts at most one extra job, after that check has passed on the
// branch. It shares the local budget and only has until the other checks
// finish. A retry or a failure of an ordinary check ends the experiment.
func (p *predictedCheck) watch(ctx context.Context, run *checkRun, s *staged, found passes, timings []Timing) {
	ctx, p.cancel = context.WithCancel(ctx)
	failed := run.onFailure
	run.onFailure = func(check string, sure bool) {
		p.cancel()
		if failed != nil {
			failed(check, sure)
		}
	}
	run.onPass = func(c plannedCheck, res Result) {
		if c.name != s.predict || p.done != nil || ctx.Err() != nil || !c.Anywhere || len(c.Needs) > 0 || c.all {
			return
		}
		limit := predictionBudget(c.name, res.Run, timings)
		if limit == 0 {
			return
		}
		p.done = make(chan predictionResult, 1)
		go func() {
			ctx, cancel := context.WithTimeout(ctx, limit)
			defer cancel()
			p.done <- run.tryPrediction(ctx, s, c, found, res.Run)
		}()
	}
}

// Limit speculation to checks that ran locally in less than half their
// recent median landing time. Bound the extra work even on a slow checkout.
func predictionBudget(name string, took time.Duration, timings []Timing) time.Duration {
	if took <= 0 {
		return 0
	}
	var landings []Timing
	for _, t := range timings {
		if t.By == "land" && slices.ContainsFunc(t.Checks, func(c CheckTime) bool { return c.Name == name }) {
			landings = append(landings, t)
			if len(landings) == keepTimings {
				break
			}
		}
	}
	half := time.Duration(typicalDuration(name, landings) * float64(time.Second) / 2)
	if took >= min(half, 30*time.Second) {
		return 0
	}
	return min(half, 30*time.Second)
}

func (t *Trib) tryPrediction(ctx context.Context, s *staged, c plannedCheck, found passes, took time.Duration) predictionResult {
	local, ok := t.backend.(*Local)
	if !ok {
		return predictionResult{}
	}
	at, err := t.repo.steps()
	if err != nil {
		return predictionResult{}
	}
	log := at.loadPredictions(s.id(t.clean), s.target)
	p := log.Checks[c.name]
	if !p.valid() || p.Tip != c.key || p.Queue == c.key || p.Ahead >= 4 || !isID(log.Tree) {
		return predictionResult{}
	}
	c.key = p.Queue
	if len(found[c.key]) > 0 || t.doubts(c) || ctx.Err() != nil {
		return predictionResult{}
	}
	// Treat the file shared with the foreground process only as a hint.
	// Derive the actual key from the checkout and the staged command.
	commit, err := t.repo.commitTree(ctx, "trib: predicted check\n", log.Tree)
	if err != nil {
		return predictionResult{}
	}
	in, err := t.input(c, commit)
	if err != nil || in.key(c) != c.key || in.note != "" {
		return predictionResult{}
	}
	job, err := t.job(ctx, c, commit)
	if err != nil || ctx.Err() != nil {
		return predictionResult{}
	}
	// A fresh checkout, no retries, no mute exceptions or failure history.
	// Required jobs may have been waiting when this one finished.
	// Only try for spare capacity while there is time for a full run.
	var res Result
	for {
		res, err = local.run(ctx, job.scheduled(), io.Discard, true)
		if !errors.Is(err, errBusy) {
			break
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) <= took+time.Second {
			return predictionResult{}
		}
		select {
		case <-ctx.Done():
			return predictionResult{}
		case <-time.After(time.Second):
		}
	}
	if res.Run <= 0 {
		return predictionResult{}
	}
	state := "failed"
	if err != nil || ctx.Err() != nil || res.Late > 0 {
		state = "stopped"
	} else if res.Passed() && len(res.Muted) == 0 {
		state = "passed"
	}
	return predictionResult{c.name, c.key, state, res.Run, res.on, res.Memory}
}

type predictionResult struct {
	name   string
	key    EvidenceKey
	state  string
	run    time.Duration
	on     Platform
	memory Memory
}

func (p *predictedCheck) finish(out io.Writer, trailers []string, err error) []string {
	if p.cancel != nil {
		p.cancel()
	}
	if p.done == nil {
		return trailers
	}
	r := <-p.done
	if r.name == "" || err != nil {
		return trailers
	}
	fmt.Fprintf(out, "  predicted  %s %s in %s\n", r.name, r.state, round(r.run))
	if r.state == "passed" {
		trailers = append(trailers, afterMemory(trailer(r.name, r.key, r.run, r.on), r.memory))
	}
	return append(trailers, fmt.Sprintf("%s: %s %s %s %s", predictedTrailer, r.name, r.key, r.state, round(r.run)))
}
