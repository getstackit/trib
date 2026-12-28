package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// While the first request is held, the second changes both inputs.
// A third request arrives after prediction and only changes the API.
func TestOpenBatchKeepsMatchingChecks(t *testing.T) {
	a, b := twoMachines(t)
	gate := filepath.Join(t.TempDir(), "go")
	a.write("api/base", "")
	a.write("web/base", "")
	a.write("hold/base", "")
	a.write("trib.yaml", fmt.Sprintf(`predict_checks: true
checks:
  hold:
    run: while test -e hold/one && ! test -e %[1]s; do sleep 0.02; done
    files: [hold]
  web:
    run: if test -e web/two; then echo web >> %[2]s; fi
    files: [web]
  api:
    run: if test -e api/three; then echo new >> %[2]s; elif test -e api/two; then echo old >> %[2]s; fi
    files: [api]
stages:
  - {name: fast, checks: [hold, web, api]}
`, gate, a.log))
	a.git("commit", "-qm", "test open batches")
	a.git("push", "-q", "origin", "main")
	_, addr := pooled(t, b)
	for range 4 {
		worker(t, a, addr, "fast=1,other=1", 1)
	}
	stop := b.watch()
	defer stop()
	patiently(t, "main passes", func() bool { return b.verified("fast") })
	a.work("one", "hold/one", "")
	a.handOver()
	patiently(t, "one checks", a.checkingOne)
	a.work("two", "web/two", "")
	a.write("api/two", "")
	a.git("commit", "-qm", "both")
	a.handOver()
	log := func() string { v, _ := os.ReadFile(a.log); return string(v) }
	patiently(t, "both checks start before the first batch lands", func() bool { return strings.Contains(log(), "web") && strings.Contains(log(), "old") })
	a.work("three", "api/three", "")
	a.handOver()
	patiently(t, "all three requests are visible", func() bool { return len(a.queued().Requests) == 3 })
	if err := os.WriteFile(gate, nil, 0600); err != nil {
		t.Fatal(err)
	}
	patiently(t, "all three land", func() bool { return len(a.queued().Landed) == 3 })
	msg := a.git("log", "-1", "--format=%B", a.remoteMain())
	if !strings.Contains(msg, "together=2") || strings.Count(log(), "web") != 1 || strings.Count(log(), "old") != 1 || strings.Count(log(), "new") != 1 {
		t.Fatalf("runs: %s\n%s\n%s", log(), msg, b.said())
	}
}

func TestEarlyChecksStopOnlyChangedInputs(t *testing.T) {
	checks := earlyChecks{}
	add := func(name string) plannedCheck {
		c := plannedCheck{name: name, key: evidenceKey(name, "command"), kind: "fast"}
		ctx, cancel := context.WithCancel(t.Context())
		e := &earlyCheck{check: c, done: make(chan struct{}), stop: cancel}
		go func() { <-ctx.Done(); close(e.done) }()
		checks[name] = e
		return c
	}
	defer checks.stop()
	a, b := add("one"), add("two")
	changed := checks[b.name]
	b.key = evidenceKey("other", "command")
	checks.retain([]plannedCheck{a, b})
	select {
	case <-changed.done:
	default:
		t.Fatal("stale job still running")
	}
	if len(checks) != 1 || checks[a.name] == nil {
		t.Fatal("lost matching job")
	}
	select {
	case <-checks[a.name].done:
		t.Fatal("matching job stopped")
	default:
	}
}

func TestPreviewYieldsWithoutQueuingAgain(t *testing.T) {
	p := newPool(Repo{}, testPassword, io.Discard)
	w := &poolWorker{Name: "w", Take: map[string]int{Other: 2}, Most: 2, running: map[string]int{}, asks: make(chan attemptID, 1)}
	p.workers[w.Name] = w
	job := Job{Check: "predicted", Kind: "fast", Aside: true}
	first := p.startIdle(t.Context(), job)
	if first == nil {
		t.Fatal("an idle worker was available")
	}
	defer first.silent.Stop()
	first.came = time.Now().Add(-2 * maxBehind)
	w.asks = make(chan attemptID, 1)
	if p.startIdle(t.Context(), job) != nil {
		t.Fatal("started on a busy worker")
	}
	required := &task{job: Job{Check: "required", Kind: "fast"}, ctx: t.Context(), came: time.Now()}
	p.locked(func() { p.put(required) })
	if required.worker != w || len(p.waiting) != 0 {
		t.Fatal("prediction held up required work")
	}
	defer required.silent.Stop()
	select {
	case o := <-first.ended:
		if !errors.Is(o.err, context.Canceled) {
			t.Fatalf("got %v", o.err)
		}
	default:
		t.Fatal("prediction still running")
	}
}

func TestFailedPredictionRunsNormally(t *testing.T) {
	f := newFixture(t)
	f.write("trib.yaml", "checks:\n  good: echo ran >> "+f.log+"\nstages:\n  - {name: fast, checks: [good]}\n")
	f.commit("configure")
	head := f.git("rev-parse", "HEAD")
	config, err := f.repo.config(head)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := f.planChecks(config, config.Stages[0], head, nil)
	if err != nil {
		t.Fatal(err)
	}
	job, err := f.job(t.Context(), checks[0], head)
	if err != nil {
		t.Fatal(err)
	}
	early := &earlyCheck{check: checks[0], limit: job.Limit, started: time.Now(), done: make(chan struct{}), result: Result{outcome: jobFailed}}
	close(early.done)
	tr, err := (checkRun{Trib: f.Trib, early: earlyChecks{"good": early}}).execute(t.Context(), head, checks, nil)
	if err != nil || len(tr) != 1 || f.runs() != 1 {
		t.Fatalf("%v, %v, ran %d times", tr, err, f.runs())
	}
}
