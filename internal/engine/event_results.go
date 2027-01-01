package engine

import "time"

// checkEvent says what happened to a check, if anything did.
func checkEvent(was, now CheckStatus) (e Event, ok bool) {
	if was.State == now.State && was.Evidence == now.Evidence {
		return e, false
	}
	e = Event{Check: now.Name, Why: now.why}
	switch {
	case now.State == CheckStateRunning:
		e.Kind = CheckStarted
	case now.State == CheckStateFailed:
		e.Kind, e.Seconds, e.Memory, e.Tests = CheckFailed, now.Seconds, now.Memory, now.Tests
	case now.State == CheckStatePassed && (now.Evidence != "" || now.Reused):
		e.Kind, e.Evidence = CheckSkipped, now.Evidence
	case now.State == CheckStatePassed:
		e.Kind, e.Seconds, e.Memory, e.Muted = CheckPassed, now.Seconds, now.Memory, now.Muted
	case was.State == CheckStateRunning && now.lost.Why != "":
		e.Kind, e.Why, e.Worker, e.Reason = CheckInterrupted, now.lost.Why, now.lost.Worker, ReasonLostWorker
		if e.Why == madeWay {
			e.Reason = ReasonMadeWay
		}
		if was.Started != nil {
			e.Seconds = max(0, time.Since(*was.Started).Seconds())
		}
	case was.State == CheckStateRunning && now.State == CheckStateWaiting:
		// Without a reason it doesn't run again, because something else failed or trib stops.
		e.Kind, e.Reason = CheckStopped, now.reason
		if was.Started != nil {
			e.Seconds = max(0, time.Since(*was.Started).Seconds())
		}
	default:
		return e, false
	}
	// The turn callback names the worker that actually took this try.
	// Results can clear the turn, so read the preceding running state.
	switch e.Kind {
	case CheckStarted:
		e.Worker = now.lost.Worker
	case CheckPassed, CheckFailed, CheckStopped:
		e.Worker = was.lost.Worker
		if e.Kind.ranCheck() {
			e.Depot = now.Depot
		}
	}
	return e, true
}

// CheckStatus reconstructs the progress recorded by checkEvent. A retry
// starts a new attempt, and a skip is a pass backed by earlier evidence.
func (e *Event) CheckStatus() (CheckStatus, bool) {
	c := CheckStatus{Name: e.Check, Seconds: e.Seconds, Memory: e.Memory, Depot: e.Depot}
	switch e.Kind {
	case CheckStarted:
		started := e.Time
		c.State, c.Started = CheckStateRunning, &started
	case CheckPassed:
		c.State, c.Muted = CheckStatePassed, e.Muted
	case CheckSkipped:
		c.State, c.Evidence, c.Reused = CheckStatePassed, e.Evidence, e.Evidence == ""
	case CheckInterrupted, CheckStopped:
		c.State, c.Seconds = CheckStateWaiting, 0
	case CheckFailed:
		c.State, c.Tests = CheckStateFailed, e.Tests
	default:
		return CheckStatus{}, false
	}
	return c, true
}

// ranCheck excludes reused passes from the cost of completed checks.
func (k EventKind) ranCheck() bool {
	return k == CheckPassed || k == CheckFailed
}

// failedRun counts both a batch that had to be split and a single failure.
// Stopped, postponed and interrupted runs do not establish a failure.
func failedRun(state string) bool {
	return state == RunFailed || state == RunSplit
}
