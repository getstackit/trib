package engine

import (
	"encoding/json"
	"flag"
	"slices"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

var disproofCases = flag.String("sim.disproof", "", "Disproof counterexample schedules from script/formal")

type disproofCase struct {
	Fault   string
	Actions []string
	Failure int
	Needed  []int
}

// Use the order of actions and the outstanding obligations in the TLC
// trace. Never import the mutant's saved state or its (wrong) decision.
func TestDisproofCounterexamples(t *testing.T) {
	cases := []disproofCase{
		{Fault: "overflow", Actions: []string{"Claim", "Fail", "FloodFailure", "Stage/Publish"}, Failure: 2, Needed: []int{1, 2}},
		{Fault: "echo", Actions: []string{"Claim", "Fresh", "Timeout", "Prepare/Retire", "Heartbeat", "Restart/ReadProgress"}},
		{Fault: "stale", Actions: []string{"Claim", "Fail", "Fresh", "Timeout", "Prepare/Retire", "Stage/Publish", "Restart/ReadProgress"}, Failure: 2, Needed: []int{2}},
		{Fault: "repeat", Actions: []string{"Claim", "Fail", "Fresh", "Timeout", "Prepare/Retire", "Stage/Publish", "Restart/ReadProgress"}, Failure: 1, Needed: []int{1}},
		{Fault: "live", Actions: []string{"Fresh", "FloodPass", "Prepare/Retire", "Restart/ReadProgress"}},
	}
	if *disproofCases != "" {
		cases = nil
		if err := json.Unmarshal([]byte(*disproofCases), &cases); err != nil || len(cases) == 0 {
			t.Fatalf("invalid Disproof schedules: %v", err)
		}
	}
	for _, schedule := range cases {
		t.Run(schedule.Fault, func(t *testing.T) {
			a, b := twoMachines(t)
			onFakeClock(t, func(t *testing.T) { schedule.replay(t, a, b) }, a, b)
		})
	}
}

func (s disproofCase) replay(t *testing.T, a, b *fixture) {
	const stage = "fast"
	ctx := t.Context()
	keys := map[int]EvidenceKey{1: "first", 2: "second"}
	fail := func(w *Trib, k int) {
		if w == nil || keys[k] == "" {
			t.Fatalf("cannot publish failure %d", k)
		}
		w.live.cleaned(CleanCheck{}, Timing{}, nil, []Disproof{{Key: keys[k], Time: time.Now()}})
	}
	flood := func(w *Trib, count int) {
		events := make([]Event, count)
		for i := range events {
			events[i] = Event{Kind: CheckSkipped, Run: "other", Check: "other"}
		}
		w.events.record(events...)
		w.events.mu.Lock()
		defer w.events.mu.Unlock()
		if n := len(w.events.pending); n != maxPending {
			t.Fatalf("buffer after %d ordinary events has %d entries, want %d", count, n, maxPending)
		}
	}
	// Disproof.Init starts with the first failure already published.
	old := traceWatcher(t, a, stage)
	fail(old, 1)
	flushTrace(t, old)
	time.Sleep(time.Second)
	var next, reader *Trib
	for i, action := range s.Actions {
		t.Logf("%d %s", i+1, action)
		switch action {
		case "Claim":
			next = traceWatcher(t, b, stage)
		case "Fail":
			fail(next, s.Failure)
		case "FloodFailure":
			flood(next, maxPending)
		case "FloodPass":
			// Leave room for the invalidation but displace the earlier live report.
			flood(old, maxPending-1)
		case "Stage/Publish":
			if next == nil {
				t.Fatal("publication without a claim")
			}
			flushTrace(t, next)
		case "Heartbeat":
			next.live.update(func(*Report) {})
			flushTrace(t, next)
		case "Fresh":
			old.live.trust(plannedCheck{key: keys[1]})
		case "Timeout":
			time.Sleep(quietAfter + time.Second)
		case "Prepare/Retire":
			flushTrace(t, old)
		case "ReplaceProgress":
			if err := a.repo.publish(ctx, protocol.Live+stage, asJSON(t, Report{Target: "new"}), true); err != nil {
				t.Fatal(err)
			}
		case "Restart/ReadProgress":
			reader = traceWatcher(t, b, stage)
		case "Replan":
			reader = old
		default:
			t.Fatalf("unsupported Disproof action %q", action)
		}
	}
	if s.Fault == "unbounded" {
		if !slices.Contains(s.Actions, "FloodPass") && !slices.Contains(s.Actions, "FloodFailure") {
			t.Fatal("missing buffer overflow")
		}
		return
	}
	// Recorded concerns the actual invalidation ref. The other invariants
	// concern what a watcher will trust without an extra sync.
	var saved invalidations
	if s.Fault == "snapshot" || s.Fault == "overflow" {
		if _, _, err := b.sync(ctx, "main"); err != nil {
			t.Fatal(err)
		}
		if err := b.repo.readReport(protocol.Disproved+stage, &saved); err != nil {
			t.Fatal(err)
		}
	} else if reader == nil {
		t.Fatal("no watcher read the disproofs")
	}
	for _, k := range []int{1, 2} {
		blocked := disprovedBy(saved.Disproved, keys[k])
		if reader != nil {
			blocked = reader.disproved(stage, keys[k])
		}
		want := slices.Contains(s.Needed, k)
		if (s.Fault == "stale" || s.Fault == "echo") && next.disproved(stage, keys[k]) != want {
			t.Errorf("publishing watcher has stale decision for key %d", k)
		}
		if blocked != want {
			t.Errorf("key %d blocked = %t, want %t after %v", k, blocked, want, s.Actions)
		}
	}
}
