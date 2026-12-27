package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
)

// RunID identifies one run, which can span several attempts to land.
type RunID string

// Run is one go at landing some work: that work is merged into Base, checked once, and then
// it lands or it doesn't. Whatever happens in it says which run that was. It is still the
// same run if a lone failure is tried again to make sure, or if other work overtakes it.
type Run struct {
	ID RunID `json:"id"`
	// From is the run that failed and was split into this one and others.
	From RunID  `json:"from,omitempty"`
	Base string `json:"base"`
}

// How a run ended that didn't land anything.
const (
	RunPassed      = "passed"      // it was beside what was landing, and its work lands in another run
	RunSplit       = "split"       // to find out which of the work is to blame
	RunFailed      = "failed"      // there was only one piece of work
	RunStopped     = "stopped"     // its checks fail without the work too, so the line stopped
	RunPostponed   = "postponed"   // it has to be tried again, and Why has the reason
	RunInterrupted = "interrupted" // trib had to stop, or couldn't go on
)

func (l *lander) newRun(from RunID, base string) Run {
	if l.nextRunID != nil {
		return Run{ID: l.nextRunID(l.branch), From: from, Base: base}
	}
	id := make([]byte, 6)
	rand.Read(id)
	return Run{ID: RunID(hex.EncodeToString(id)), From: from, Base: base}
}

// startRun writes down what a run is about, unless that was said already.
func (l *lander) startRun(run Run, work []Request, checked []string) {
	first := work[0]
	e := Event{Kind: RunStarted, Title: first.Title, By: first.Author, Among: len(work), Run: string(run.ID), From: string(run.From), Base: run.Base, Checked: checked}
	for _, q := range work {
		e.Branches, e.Commits, e.Landings = append(e.Branches, q.Branch), append(e.Commits, q.SHA), append(e.Landings, string(q.id()))
	}
	l.events.record(e)
}

// checkedBefore returns the runs beside the landing that passed with some of this work.
func (l *lander) checkedBefore(work []Request) (runs []string) {
	if l.groups == nil {
		return nil
	}
	for _, q := range work {
		if run := l.groups.passed[q.SHA]; run != "" && !slices.Contains(runs, string(run)) {
			runs = append(runs, string(run))
		}
	}
	return runs
}

// ending is what there is to say about the end of a run that landed nothing.
func (a *attempt) ending() Event {
	q := a.work[0]
	return Event{Kind: RunEnded, Commit: q.SHA, Branch: q.Branch, Title: q.Title, By: q.Author, Landing: string(q.id()), Among: len(a.work),
		Run: string(a.run.ID), From: string(a.run.From), Base: a.run.Base, Checks: names(a.failed)}
}

// endRun writes down why a run didn't land anything. If it did, the commits say so.
func (l *lander) endRun(ctx context.Context, a *attempt, err error) {
	if len(a.work) == 0 {
		return
	}
	e := a.ending()
	switch outcome := a.outcome.(type) {
	case landedCommits, overtaken:
		return // the commits say so, or the run goes on
	case stoppedLanding:
		e.State, e.Why = RunStopped, outcome.why
	case postponedLanding:
		e.State, e.Why, e.Reason = RunPostponed, outcome.why, outcome.reason
	case *failedLanding:
		e.Why = outcome.why
		switch {
		case len(a.work) > 1:
			e.State = RunSplit
		case outcome.probe != nil && outcome.probe.second != nil:
			e.State, e.Why, e.Reason = RunPostponed, outcome.why+outcome.probe.why, ReasonMakingSure
		default:
			e.State = RunFailed
		}
	case nil:
		e.State, e.Reason = RunPostponed, ReasonNoAnswer
	}
	if err != nil || ctx.Err() != nil {
		e.State, e.Reason, e.Why = RunInterrupted, ReasonRunStopped, ""
		if ctx.Err() == nil {
			e.Why, e.Reason = err.Error(), ReasonRunError
		} else {
			e.Why = a.failureReason()
		}
	}
	l.events.record(e)
}

// failureReason excludes delays, which say nothing about the work itself.
func (a *attempt) failureReason() string {
	switch result := a.outcome.(type) {
	case *failedLanding:
		return result.why
	case stoppedLanding:
		return result.why
	}
	return ""
}
