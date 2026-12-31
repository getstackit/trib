package engine

import (
	"encoding/json"
	"flag"
	"slices"
	"testing"
)

var quarantineCases = flag.String("sim.quarantine", "", "Quarantine counterexamples from script/formal")

type protocolCase struct {
	Fault   string
	Actions []string
}

func TestQuarantineCounterexamples(t *testing.T) {
	runCounterexamples(t, *quarantineCases, protocolCase.replayQuarantine)
}

func runCounterexamples(t *testing.T, data string, replay func(protocolCase, *testing.T)) {
	t.Helper()
	if data == "" {
		t.Skip("run with script/formal --counterexamples")
	}
	var cases []protocolCase
	if err := json.Unmarshal([]byte(data), &cases); err != nil || len(cases) == 0 {
		t.Fatalf("invalid schedules: %v", err)
	}
	for _, schedule := range cases {
		t.Run(schedule.Fault, func(t *testing.T) { replay(schedule, t) })
	}
}

// Only the order of operations comes from TLC. Derive the suspects
// from the writer's commits and inspect the remote after publication.
func (s protocolCase) replayQuarantine(t *testing.T) {
	a, b := quarantining(t, twoWays)
	ctx := t.Context()
	l := &lander{Trib: b.Trib, branch: "main"}
	var suspects []string
	var ready *preparedLanding
	var head string
	var restored, verified bool
	for i, action := range s.Actions {
		t.Logf("%d %s", i+1, action)
		if (l == nil) != (action == "Resume") {
			t.Fatalf("expected a crash immediately before Resume at step %d", i+1)
		}
		switch action {
		case "Break":
			a.git("pull", "-q", "--ff-only", "origin", "main")
			if len(suspects) == 0 {
				a.pushAll("x", "broken")
			} else {
				a.pushAll("y", "broken2")
			}
			suspects = append(suspects, a.git("rev-parse", "main^"), a.remoteMain())
		case "Repair":
			if _, _, err := l.sync(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			base := a.remoteMain()
			if _, err := l.quarantine(ctx, base, 1); err != nil {
				t.Fatal(err)
			}
			if a.remoteMain() == base || a.files() != "trib.yaml" {
				t.Fatal("repair did not restore the verified tree")
			}
		case "Notify":
			if err := l.publish(ctx); err != nil {
				t.Fatal(err)
			}
		case "Crash":
			l = nil
			ready = nil
		case "Resume":
			l = restartQuarantine(t, b)
			if q := l.report.Quarantine; !q.open() || !slices.Equal(q.undecided(), suspects) {
				t.Fatalf("after restart got %+v, want %v", q, suspects)
			}
			verified = s.Fault == "late" && len(suspects) == 4
		case "Sort":
			if _, _, err := l.sync(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			head = a.remoteMain()
			q := l.report.Quarantine
			if !q.open() || len(suspects) == 0 {
				t.Fatal("no open quarantine to sort")
			}
			back, out, err := l.sort(ctx, head, "fast", q.undecided())
			if err != nil {
				t.Fatal(err)
			}
			q.Out = append(q.Out, out...)
			if restored {
				if back != nil {
					t.Fatalf("would put back %v again", back.restores)
				}
				continue
			}
			if back == nil || !slices.Equal(back.restores, []string{suspects[0]}) {
				t.Fatalf("unexpected restoration: %+v", back)
			}
			batch, err := l.planLanding(pendingWork(head, []Request{*back}), &attempt{head: head})
			if err != nil || batch == nil {
				t.Fatalf("planning restoration: %v", err)
			}
			ready, err = l.prepareLanding(ctx, batch)
			if err != nil || ready == nil {
				t.Fatalf("checking restoration: %v", err)
			}
		case "PutBack":
			// The repaired implementation can diverge from the faulty
			// execution at Sort. There must then be nothing to push.
			if restored {
				if ready != nil || a.remoteMain() != head {
					t.Fatal("second restoration")
				}
				verified = s.Fault == "again"
				continue
			}
			if ready == nil {
				t.Fatal("no prepared restoration")
			}
			before := a.remoteMain()
			commits, err := ready.apply(ctx)
			if err != nil {
				t.Fatal(err)
			}
			ready = nil
			if before != head {
				if len(commits) != 0 || a.remoteMain() != before {
					t.Fatal("overwrote a competing push")
				}
				verified = s.Fault == "lease"
				continue
			}
			if len(commits) != 1 || a.remoteMain() != commits[0] || a.files() != "trib.yaml x" {
				t.Fatalf("restored %v, files %s", commits, a.files())
			}
			restored = true
			suspects = suspects[1:]
			verified = s.Fault == "culprit"
		default:
			t.Fatalf("unsupported Quarantine action %q", action)
		}
	}
	if !verified {
		t.Fatalf("did not exercise %s with %v", s.Fault, s.Actions)
	}
}
