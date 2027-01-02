package engine

import (
	"errors"
	"flag"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

var takeoverCases = flag.String("sim.takeover", "", "Takeover counterexamples from script/formal")

func TestTakeoverCounterexamples(t *testing.T) {
	runCounterexamples(t, *takeoverCases, protocolCase.replayTakeover)
}

func (s protocolCase) replayTakeover(t *testing.T) {
	a, b := twoMachines(t)
	if s.Fault == "heartbeat" {
		onFakeClock(t, func(t *testing.T) { s.replaySilence(t, a, b) }, a, b)
		return
	}
	ctx := t.Context()
	client := a.again()
	client.work("pending", "file", "work")
	client.handOver()
	marker := protocol.RequestPrefix("main") + "pending"
	pending := a.atRemote(marker)
	a.events, b.events = asWatch(a, time.Hour), asWatch(b, 0)
	l := lander{Trib: a.Trib, branch: "main"}
	const logRef = protocol.Events + "main"
	const queueRef = protocol.Queue + "main"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Only the event log is brought up to date. The queue ref may
	// still be missing in the new watcher's clone when it recovers.
	read := func(f *fixture) {
		t.Helper()
		if f.atRemote(logRef) != "" {
			must(f.repo.fetchEvents(ctx, logRef))
		}
		_, err := f.events.log.read()
		must(err)
	}
	var work Request
	var base, repair, claimed, decided string
	var restored, interrupted, blocked bool
	claims := 0
	landingPushHooks.Store(b.repo.Dir, func([]string) { claims++ })
	t.Cleanup(func() { landingPushHooks.Delete(b.repo.Dir); landingPushHooks.Delete(a.repo.Dir) })
	for i, action := range s.Actions {
		t.Logf("%d %s", i+1, action)
		switch action {
		case "PlanLand":
			_, _, err := a.sync(ctx, "main")
			must(err)
			base = a.remoteMain()
			scan, err := a.repo.scan("main", base)
			must(err)
			if len(scan.requests) != 1 || string(scan.requests[0].id()) != pending {
				t.Fatal("expected the pending request")
			}
			work = scan.requests[0]
		case "Land":
			if claimed == "" || !a.events.takenOver("queue/main") {
				t.Fatal("missing takeover before the ordinary landing")
			}
			moved, err := l.push(ctx, base, work.SHA, work)
			must(err)
			if moved || b.remoteMain() != work.SHA || b.atRemote(marker) != "" || b.atRemote(logRef) != claimed {
				t.Fatal("expected the merge and marker deletion without a stale report")
			}
			return
		case "PlanRepair":
			base = a.remoteMain()
			a.write("repair", "restored")
			a.recordStaged("repair main")
			repair = a.git("rev-parse", "HEAD")
			l.report.Quarantine = &Quarantine{Commit: repair, Suspects: []string{base}}
		case "ReadOld":
			read(a)
		case "ReadNew":
			read(b)
		case "Repair", "ReadDuringRepair":
			if action == "ReadDuringRepair" {
				landingPushHooks.Store(a.repo.Dir, func([]string) {
					landingPushHooks.Delete(a.repo.Dir)
					read(b)
					interrupted = true
				})
			}
			moved, err := l.push(ctx, base, repair)
			if s.Fault == "ownership" {
				if !errors.Is(err, errTakenOver) || a.remoteMain() != base || a.atRemote(logRef) != claimed || a.atRemote(queueRef) != "" {
					t.Fatalf("stale repair not blocked: %v", err)
				}
				blocked = true
				continue
			}
			must(err)
			decided = a.atRemote(logRef)
			if moved || a.remoteMain() != repair || decided == "" {
				t.Fatal("repair not published with its report")
			}
		case "Claim", "ClaimAndRestore":
			if action == "ClaimAndRestore" {
				next := lander{Trib: b.Trib, branch: "main"}
				must(next.restoreQueue(ctx))
				saved := next.report.Quarantine
				restored = saved != nil && saved.Commit == repair
			} else {
				must(b.events.claim(ctx, "queue/main"))
			}
			claimed = b.atRemote(logRef)
			if claimed == "" || claimed == decided {
				t.Fatal("missing claim")
			}
		default:
			t.Fatalf("unsupported Takeover action %q", action)
		}
	}
	if pending == "" || a.atRemote(marker) != pending {
		t.Fatal("lost a pending request during takeover")
	}
	if s.Fault == "ownership" {
		if !blocked || claimed == "" || repair == "" || !a.events.takenOver("queue/main") {
			t.Fatal("no active takeover")
		}
		return
	}
	if decided == "" || claimed == "" || b.atRemote(logRef) != claimed || b.remoteMain() != repair {
		t.Fatal("missing repair or takeover")
	}
	// Verify the remote history independently of the claiming writer.
	must(a.repo.fetch(ctx, "main"))
	includes, err := a.repo.contains(claimed, decided)
	must(err)
	var q QueueReport
	must(a.repo.readReport(queueRef, &q))
	if !includes || q.Quarantine == nil || q.Quarantine.Commit != repair {
		t.Fatal("claim lost the repair")
	}
	if s.Fault == "forget" && !restored {
		t.Fatal("did not restore the claimed decision")
	}
	if s.Fault == "lease" && (!interrupted || claims != 2) {
		t.Fatalf("expected a rejected claim and a retry, saw %d pushes", claims)
	}
}

func (s protocolCase) replaySilence(t *testing.T, a, b *fixture) {
	ctx := t.Context()
	older, newer := asWatch(a, time.Hour), asWatch(b, 0)
	for _, action := range s.Actions {
		switch action {
		case "ReadNew":
			if _, err := newer.log.read(); err != nil {
				t.Fatal(err)
			}
		case "Claim":
			if err := newer.claim(ctx, "queue/main"); err != nil {
				t.Fatal(err)
			}
		case "Timeout":
			time.Sleep(quietAfter + time.Second)
		case "Compact":
			newer.log.since = 2 * keepEvents
			if err := newer.flush(ctx, nil, Event{Kind: "unrelated"}); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("unexpected timeout action %s", action)
		}
		if action != "ReadNew" {
			if err := a.repo.fetchEvents(ctx, older.log.ref); err != nil {
				t.Fatal(err)
			}
			if got := older.takenOver("queue/main"); got != (action == "Claim") {
				t.Fatalf("after %s, taken over = %t", action, got)
			}
		}
	}
}
