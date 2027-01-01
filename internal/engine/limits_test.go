package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLimitFollowsTheUsualTime(t *testing.T) {
	for _, tc := range []struct {
		c    plannedCheck
		want time.Duration
	}{
		{plannedCheck{workerSeconds: 600}, 30 * time.Minute},
		{plannedCheck{workerSeconds: 600, second: true}, 20 * time.Minute},
		{plannedCheck{workerSeconds: 2}, 15 * time.Minute},
		{plannedCheck{workerSeconds: 400, second: true}, 15 * time.Minute},
		{plannedCheck{}, 0},
		{plannedCheck{workerSeconds: 200, rank: 1}, 0},
		{plannedCheck{workerSeconds: 200, rank: 1, Limit: time.Minute}, time.Minute},
	} {
		if got := watchLimits.of(tc.c); got != tc.want {
			t.Errorf("%+v: limit %s, want %s", tc.c, got, tc.want)
		}
	}
	if got := watchLimits.of(plannedCheck{workerSeconds: 200, RunsOn: "there"}); got != leastBuild {
		t.Errorf("a check that workers may have to run stops after %s", got)
	}
	if got := (limits{}).of(plannedCheck{workerSeconds: 200}); got != 0 {
		t.Errorf("limit %s without limits", got)
	}
}

func TestAutomaticTimeoutUsesWorkerPasses(t *testing.T) {
	var past []*pastCommit
	add := func(key EvidenceKey, duration time.Duration, request bool) {
		past = append(past, &pastCommit{message: "work\n" + landedTrailer + ": work", proofs: []evidence{
			{key: key, check: "test", run: duration, request: request},
		}})
	}
	for _, key := range []EvidenceKey{"a", "b", "c", "d"} {
		add(key, 10*time.Second, true)
	}
	add("e", 420*time.Second, false)
	add("f", 390*time.Second, false)
	c := plannedCheck{name: "test", kind: "fast"}
	_, timings := collect(past)
	c.estimate(nil, timings)
	if c.typical != 10 || watchLimits.of(c) != 0 {
		t.Fatalf("local timings set a timeout: %+v", c)
	}
	add("g", 360*time.Second, false)
	_, timings = collect(past)
	c.estimate(nil, timings)
	if got := watchLimits.of(c); got != 1170*time.Second || c.typical != 10 {
		t.Fatalf("limit %s, scheduling estimate %v", got, c.typical)
	}
	c.late = watchLimits.of(c)
	if !strings.Contains(c.cutOff(), "6m30s") {
		t.Fatal(c.cutOff())
	}
}

func TestACheckThatHangsIsStopped(t *testing.T) {
	a, b := healing(t, `checks:
  test:
    run: |
      trap 'echo it was waiting for a lock; kill $!; exit 0' QUIT
      test ! -e hang || { sleep 60 & wait; }
    limit: 1s
stages:
  - name: fast
    checks: [test]
`)
	b.reverts = false
	a.work("bad", "hang", "")
	a.handOver()
	stop := b.watch()
	eventually(t, "it is handed back", func() bool { return a.request("bad").State == QueueStateReturned })
	stop()
	r := a.request("bad")
	if !strings.Contains(r.Why, "trib stopped test after 1") || !strings.Contains(r.Why, "its limit in trib.yaml") {
		t.Errorf("why = %q", r.Why)
	}
	if !strings.Contains(r.Log, "it was waiting for a lock") || !strings.Contains(r.Log, "trib stopped test") {
		t.Errorf("output = %q", r.Log)
	}
}

// secondWaits is a check that fails with some work, and the second time not before there is
// a file. It passes then if that says so.
func secondWaits(dir string) string {
	return `checks:
  test:
    run: test ! -e bad || { test -e ` + dir + `/once || { touch ` + dir + `/once; exit 1; }; until test -s ` + dir + `/go; do sleep 0.02; done; grep -q pass ` + dir + `/go; }
  other:
    run: test ! -e bad || echo other >> LOG
stages:
  - name: fast
    checks: [test, other]
`
}

func TestOtherWorkLandsDuringASecondTry(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{"pass", "fail"} {
		t.Run(answer, func(t *testing.T) {
			dir := t.TempDir()
			a, b := healing(t, secondWaits(dir))
			b.reverts, b.patience, b.drain = false, 0, time.Minute // as in production
			a.work("bad", "bad", "")
			if err := a.Prioritize(t.Context(), "main", "", Priority{By: "Ada"}); err != nil {
				t.Fatal(err)
			}
			stop := b.watch()
			eventually(t, "it is tried again", func() bool { return strings.Contains(a.request("bad").Why, tryingAgain) })
			a.work("fine", "fine", "")
			a.handOver()
			eventually(t, "other work lands", func() bool { return strings.Contains(a.files(), "fine") })
			if r := a.request("bad"); r.State != QueueStateHeld || r.First == nil {
				t.Errorf("meanwhile = %+v", r)
			}
			if err := os.WriteFile(dir+"/go", []byte(answer), 0o644); err != nil {
				t.Fatal(err)
			}
			if answer == "pass" {
				eventually(t, "it lands", func() bool { return strings.Contains(a.files(), "bad") })
			} else {
				eventually(t, "it is handed back", func() bool { return a.request("bad").State == QueueStateReturned })
			}
			stop()
			if answer == "pass" {
				return
			}
			if r := a.request("bad"); strings.Join(r.Checks, " ") != "test" || strings.Contains(r.Why, tryingAgain) {
				t.Errorf("returned = %+v", r)
			}
			if t.Failed() {
				t.Logf("got:\n%s", b.out)
			}
		})
	}
}

func TestASecondTryCountsIfNothingElseLanded(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/go", []byte("pass"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, b := healing(t, secondWaits(dir))
	onFakeClock(t, func(t *testing.T) {
		b.reverts, b.patience, b.drain = false, 0, time.Minute // as in production
		a.work("bad", "bad", "")
		a.handOver()
		stop := b.watch()
		eventually(t, "it lands", func() bool { return strings.Contains(a.files(), "bad") })
		stop()
		if ran := a.ran(); ran != "other" {
			t.Errorf("ran %q, want other once\n%s", ran, b.out)
		}
	}, a, b)
}

func TestWorkIsHandedBackIfItCanNotBeTriedOnceMore(t *testing.T) {
	a, b := healing(t, secondWaits(t.TempDir()))
	b.reverts, b.patience, b.drain = false, 0, time.Minute // as in production
	inner := b.backend
	var ran atomic.Int32
	b.backend = hookBackend{b.backend, func(ctx context.Context, job Job, out io.Writer) (Result, error) {
		if job.Check == "test" && ran.Add(1) > 1 {
			return Result{}, errors.New("no worker")
		}
		return inner.Run(ctx, job, out)
	}}
	a.work("bad", "bad", "")
	a.handOver()
	stop := b.watch()
	eventually(t, "it is handed back", func() bool { return a.request("bad").State == QueueStateReturned })
	stop()
	if r := a.request("bad"); !strings.Contains(r.Why, "couldn't try that once more: test: no worker") || len(r.Checks) != 1 {
		t.Errorf("returned = %+v", r)
	}
	if n := ran.Load(); n != 1+2*probeTries { // on main, and then on the work
		t.Errorf("ran %d times:\n%s", n, b.out)
	}
}

// Return deterministic timeouts without waiting for the watcher's minimum.
type slowBatchBackend struct {
	web, api            atomic.Int32
	first, retry, other Result
	kept                atomic.Bool
}

func (b *slowBatchBackend) Run(_ context.Context, j Job, _ io.Writer) (Result, error) {
	if j.Check == "web" {
		b.web.Add(1)
		return b.other, nil
	}
	if b.api.Add(1) == 1 {
		return b.first, nil
	}
	check, _ := j.check()
	b.kept.Store(check.Keep)
	return b.retry, nil
}

func TestTimeoutKeepsBatchTogether(t *testing.T) {
	for _, ahead := range []bool{false, true} {
		t.Run(map[bool]string{true: "group", false: "direct"}[ahead], func(t *testing.T) {
			_, b, g, waiting := grouping(t, parts, "web/a", "api/b")
			head := b.git("rev-parse", "origin/main")
			backend := &slowBatchBackend{first: Result{Late: 5 * time.Minute}, retry: Result{outcome: jobPassed, Run: time.Second}, other: Result{outcome: jobPassed, Run: 2 * time.Second}}
			g.backend = backend
			g.stage, g.ctx, g.done, g.ahead = "fast", t.Context(), make(bell, 1), ahead
			g.events = newRecorder(b.repo, "main")
			defer g.drop()
			if ahead {
				if _, err := g.choose(head, waiting); err != nil || len(g.running) != 1 {
					t.Fatalf("start: %v, %d groups", err, len(g.running))
				}
				<-g.running[0].done
				if err := g.takeAnswers(head, waiting); err != nil || len(g.ready) != 2 || len(g.split) != 0 {
					t.Fatalf("group split: %v, %v", err, g.split)
				}
			}
			a, err := g.land(t.Context(), head, waiting)
			if err != nil || !a.landed() || len(a.commits()) != 2 {
				t.Fatalf("batch: %+v, %v, %s", a, err, b.out)
			}
			if backend.api.Load() != 2 || backend.web.Load() != 1 || backend.kept.Load() || len(g.history.failed) != 0 {
				t.Fatalf("api %d, web %d, kept %v, failed %v", backend.api.Load(), backend.web.Load(), backend.kept.Load(), g.history.failed)
			}
			msg := b.git("show", "-s", "--format=%B", a.commits()[1])
			if !hasEvidenceFor(msg, "web") || !hasEvidenceFor(msg, "api") || strings.Contains(msg, "failed=") {
				t.Fatal(msg)
			}
		})
	}
}

func TestBatchTimeoutBoundaries(t *testing.T) {
	timeout := Result{Late: 5 * time.Minute}
	broken := Result{Late: 5 * time.Minute, Tests: &Tests{Results: []TestResult{{Name: "broken", State: TestFailed}}}}
	for _, tc := range []struct {
		name  string
		first Result
		limit time.Duration
		mixed bool
		want  int32
	}{
		{"stuck", timeout, 0, false, 2},
		{"explicit", timeout, time.Minute, false, 1},
		{"assertion", broken, 0, false, 1},
		{"mixed", timeout, 0, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			backend := &slowBatchBackend{first: tc.first, retry: timeout, other: Result{outcome: outcomeOf(!tc.mixed)}}
			f.backend = backend
			checks := []plannedCheck{{name: "web", key: "web", Run: "true"}, {name: "api", key: "api", Run: "true", Limit: tc.limit, keep: true}}
			r := checkRun{Trib: f.Trib, retryTimeouts: true}
			_, err := r.execute(t.Context(), f.git("rev-parse", "HEAD"), checks, nil)
			failure, ok := errors.AsType[*failure](err)
			if !ok || backend.api.Load() != tc.want || backend.web.Load() != 1 || len(failure.checks) != 1 {
				t.Fatalf("failure %+v, api %d, web %d", err, backend.api.Load(), backend.web.Load())
			}
			if tc.mixed && (failure.checks[0].name != "web" || strings.Join(failure.unfinished, ",") != "api") {
				t.Fatalf("wrong suspects %+v", failure)
			}
		})
	}
}
