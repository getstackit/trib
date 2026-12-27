package engine

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// Each start of a check gets a number and an end, whoever forgets to say so.
func TestEveryTryOfACheckHasAnEnd(t *testing.T) {
	r := newRecorder(Repo{}, "main")
	at := time.Now()
	add := func(e Event) {
		at = at.Add(time.Second)
		e.Time = at
		r.record(e)
	}
	check := func(kind EventKind, run, name string) { add(Event{Kind: kind, Run: run, Stage: "fast", Check: name}) }
	check(CheckStarted, "1", "test")
	check(CheckStarted, "2", "test")
	check(CheckFailed, "1", "test")
	check(CheckStarted, "1", "test")
	check(CheckStarted, "1", "vet")
	check(CheckPassed, "1", "vet")
	add(Event{Kind: RunEnded, Run: "1", Why: "vet failed"})
	add(Event{Kind: WorkLanded, Run: "2"})
	add(Event{Kind: CheckStarted, Stage: "soak", Check: "soak", Commit: "a"})
	add(Event{Kind: StageChecking, Stage: "soak", Commit: "a"}) // it goes on with the same one
	add(Event{Kind: StageChecking, Stage: "soak", Commit: "b"})
	add(Event{Kind: CheckStarted, Stage: "soak", Check: "soak", Commit: "b"})

	var got []string
	for _, e := range r.pending {
		got = append(got, fmt.Sprintf("%s %s%s %d %v %s", e.Kind, e.Run, e.Commit, e.Try, e.Seconds, e.Why))
	}
	want := []string{
		"check-started 1 1 0 ", "check-started 2 1 0 ", "check-failed 1 1 0 ", "check-started 1 2 0 ", "check-started 1 1 0 ", "check-passed 1 1 0 ",
		"check-stopped 1 2 3 the run ended: vet failed", "run-ended 1 0 0 vet failed",
		"check-stopped 2 1 6 the run ended", "work-landed 2 0 0 ",
		"check-started a 1 0 ", "stage-checking a 0 0 ", "check-stopped a 1 2 soak went on to b", "stage-checking b 0 0 ", "check-started b 1 0 ",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
