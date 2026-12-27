package engine

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"time"
)

// checkTries follows the checks that this process has written down, so that each try has a number
// and an end. It knows them by the landing run or the stage that they are for.
type checkTries map[string]*tried

type tried struct {
	commit string // that the stage checks
	count  map[string]int
	open   map[string]Event // checks that started and haven't ended, by name
}

// follow returns an event as it is to be written down, after the ends of checks that nobody
// wrote down before it.
func (t checkTries) follow(e Event) []Event {
	switch e.Kind {
	case RunStarted:
		if t[e.Run] != nil {
			return nil // other work landed first, and it goes on after that
		}
		t[e.Run] = &tried{count: map[string]int{}, open: map[string]Event{}}
	case RunEnded, WorkLanded, HotfixLanded:
		if e.Run == "" {
			return []Event{e}
		}
		ended := t.end(e.Run, e, ReasonRunEnded, "the run ended")
		delete(t, e.Run)
		return append(ended, e)
	case StageChecking:
		if was := t[stageTries(e.Stage)]; was != nil && was.commit != e.Commit {
			ended := t.end(stageTries(e.Stage), e, ReasonStageMoved, e.Stage+" went on to "+short(e.Commit))
			delete(t, stageTries(e.Stage))
			return append(ended, e)
		}
	case CheckStarted, CheckPassed, CheckFailed, CheckSkipped, CheckInterrupted, CheckStopped:
		of := cmp.Or(e.Run, stageTries(e.Stage))
		if e.Run == "" && t[of] != nil && t[of].commit != e.Commit {
			delete(t, of)
		}
		if t[of] == nil {
			t[of] = &tried{commit: e.Commit, count: map[string]int{}, open: map[string]Event{}}
		}
		if e.Kind == CheckStarted {
			t[of].count[e.Check]++
			t[of].open[e.Check] = e
		} else {
			delete(t[of].open, e.Check)
		}
		if e.Kind != CheckSkipped {
			e.Try = t[of].count[e.Check]
		}
	}
	return []Event{e}
}

func stageTries(stage string) string { return "stage " + stage }

// end stops the checks that are still open when something is over.
func (t checkTries) end(of string, over Event, reason Reason, why string) (events []Event) {
	if t[of] == nil {
		return nil
	}
	at := over.Time
	if at.IsZero() {
		at = time.Now()
	}
	for _, name := range slices.Sorted(maps.Keys(t[of].open)) {
		e := t[of].open[name]
		e.Kind, e.Reason, e.Why, e.Try, e.Time, e.once = CheckStopped, reason, why, t[of].count[name], at, 0
		if over.Why != "" && over.Kind == RunEnded {
			e.Why = fmt.Sprintf("%s: %s", why, over.Why)
		}
		e.Seconds = max(0, at.Sub(t[of].open[name].Time).Seconds())
		events = append(events, e)
	}
	return events
}
