package engine

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// web finishes before the worker is replaced, api is interrupted.
type interruptedBackend struct {
	Backend
	webDone chan struct{}
	stop    context.CancelFunc
}

func (b interruptedBackend) Run(ctx context.Context, job Job, out io.Writer) (Result, error) {
	if job.Check == "web" {
		defer close(b.webDone)
		return b.Backend.Run(ctx, job, out)
	}
	select {
	case <-b.webDone:
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	b.stop()
	<-ctx.Done()
	return Result{}, ctx.Err()
}

func TestInterruptedLanding(t *testing.T) {
	version := strings.Repeat("a", 40)
	a, b := twoMachines(t)
	a.withParts(parts)
	a.git("push", "-q", "origin", "main")
	a.work("feature", "web/x", "ok")
	a.handOver()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ref, _, err := b.sync(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	l := lander{Trib: newTrib(b.repo, interruptedBackend{b.backend, make(chan struct{}), cancel}, b.out), branch: "main"}
	l.drain, l.version = 60*time.Millisecond, version
	if _, err = l.turn(ctx, ref); err == nil {
		t.Fatal("expected interruption")
	}
	if ran := a.ran(); ran != "web" {
		t.Fatalf("first pass: %q", ran)
	}
	a.wantState("waiting", "")
	// A new lander reloads the shared report without the process cache.
	b.version = version
	b.mustTick()
	if ran := a.ran(); ran != "api" {
		t.Fatalf("after restart: %q, %s", ran, b.out)
	}
	a.wantLanded("feature")
	if message := a.git("log", "-1", "--format=%B", "origin/main"); !strings.Contains(message, " trib="+version+" checked=1") {
		t.Errorf("it should only count what this watcher checked:\n%s", message)
	}
}

func TestInterruptedEvidenceScope(t *testing.T) {
	a, _ := twoMachines(t)
	checks := []plannedCheck{{name: "test", key: "expected"}}
	for _, bad := range []string{"request", "tree", "command", "old", "clean", "platform"} {
		l := lander{Trib: newTrib(a.repo, a.backend, a.out)}
		saved := &interruptedBatch{At: time.Now(), Tree: "tree", Requests: []RequestID{"request"}, Passed: map[EvidenceKey]time.Duration{"expected": time.Second}}
		switch bad {
		case "request":
			saved.Requests[0] = "other"
		case "tree":
			saved.Tree = "other"
		case "command":
			saved.Passed = map[EvidenceKey]time.Duration{"old": time.Second}
		case "old":
			saved.At = time.Now().Add(-time.Hour)
		case "platform":
			l.decide()
			saved.On = map[EvidenceKey]Platform{"expected": elsewhere}
		case "clean":
			l.clean = true
		}
		l.report.Interrupted = saved
		l.recoverChecks(&attempt{tree: "tree", work: []Request{{marker: "request"}}}, checks)
		if len(l.history.passed) > 0 {
			t.Errorf("reused %s", bad)
		}
	}
}

func TestDrainFinishesActiveLanding(t *testing.T) {
	a, b := twoMachines(t)
	a.work("feature", "file", "ok")
	a.handOver()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ref, _, err := b.sync(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	l := lander{Trib: newTrib(b.repo, raceBackend{b.backend, cancel}, b.out), branch: "main"}
	l.drain = 5 * time.Second
	if _, err = l.turn(ctx, ref); err != nil {
		t.Fatal(err)
	}
	a.wantLanded("feature")
	if _, err = l.turn(ctx, ref); !errors.Is(err, context.Canceled) {
		t.Fatalf("started new work during drain: %v", err)
	}
}

func TestInterruptedGroup(t *testing.T) {
	for _, shutdown := range []bool{true, false} {
		t.Run(map[bool]string{true: "shutdown", false: "takeover"}[shutdown], func(t *testing.T) {
			a, b := twoMachines(t)
			a.withParts(parts)
			a.git("push", "-q", "origin", "main")
			a.work("feature", "web/x", "ok")
			a.handOver()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ref, _, err := b.sync(ctx, "main")
			if err != nil {
				t.Fatal(err)
			}
			first := &lander{Trib: newTrib(b.repo, interruptedBackend{b.backend, make(chan struct{}), func() {}}, b.out), branch: "main"}
			first.events = newRecorder(b.repo, "main")
			first.groups = &groups{lander: first, ctx: ctx, ahead: true, done: make(bell, 1)}
			defer first.groups.drop()
			if _, err := first.turn(ctx, ref); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the first check passed", func() bool { return first.groups.checkpoint() != nil })
			if shutdown {
				cancel()
				first.groups.shutdown()
				a.wantState("waiting", "")
			} else {
				if _, err := first.turn(ctx, ref); err != nil {
					t.Fatal(err)
				}
				// No last report from the old watcher.
				first.groups.drop()
			}
			if ran := a.ran(); ran != "web" {
				t.Fatalf("before restart: %q", ran)
			}
			next := &lander{Trib: newTrib(b.repo, b.backend, b.out), branch: "main"}
			next.version = strings.Repeat("b", 40)
			next.events = newRecorder(b.repo, "main")
			next.groups = &groups{lander: next, ctx: t.Context(), ahead: true, done: make(bell, 1)}
			defer next.groups.drop()
			if _, err := next.turn(t.Context(), ref); err != nil {
				t.Fatal(err)
			}
			select {
			case <-next.groups.done:
			case <-time.After(10 * time.Second):
				t.Fatal("replacement did not finish the group")
			}
			if _, err := next.turn(t.Context(), ref); err != nil {
				t.Fatal(err)
			}
			a.wantLanded("feature")
			if ran := a.ran(); ran != "api" {
				t.Fatalf("after restart: %q, %s", ran, b.out)
			}
			if message := a.git("log", "-1", "--format=%B", "origin/main"); !strings.Contains(message, " trib="+next.version+" checked=1") {
				t.Fatalf("wrong credit for recovered checks: %s", message)
			}
		})
	}
}
