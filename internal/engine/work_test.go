package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/getstackit/trib/internal/config"
)

func TestWorkerMeasurements(t *testing.T) {
	for stat, want := range map[string]time.Duration{"": -1, "throttled_usec invalid": -1, "nr_throttled 10\nthrottled_usec 1234\n": 1234 * time.Microsecond} {
		if got := throttleTime(stat); got != want {
			t.Fatalf("%q gave %s, want %s", stat, got, want)
		}
	}
	f := newFixture(t)
	w := &workshop{Trib: f.Trib}
	first := w.measure(&SentJob{}, w.logger)
	second := w.measure(&SentJob{}, w.logger)
	second()
	first()
	w.measure(&SentJob{}, w.logger)()
	if got := f.said(); strings.Count(got, "peak jobs 2") != 2 || strings.Count(got, "peak jobs 1") != 1 {
		t.Fatal(got)
	}
}

// A machine can run checks through a command that gives them its tools. The evidence is the
// same as without.
func TestChecksRunThroughACommand(t *testing.T) {
	f := newFixture(t)
	local := f.backend.(*Local)
	local.with = []string{"env", "TOOLS=here"}
	var out bytes.Buffer
	res, err := local.Run(t.Context(), Job{Check: "tools", Commit: f.git("rev-parse", "HEAD"), Command: `test "$TOOLS" = here`}, &out)
	if err != nil || !res.Passed() {
		t.Fatalf("%+v, %v: %s", res, err, &out)
	}
}

func TestMiseChecksOnWorkers(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mise"), []byte(`#!/bin/sh
set -eu
test "$MISE_TRUSTED_CONFIG_PATHS" = "$(pwd -P)"
test -f mise.toml
test "$1 $2" = "run --force"
echo "$3"
case "$3" in
  web:install) touch installed ;;
  check:web) test -f installed ;;
  fail) exit 1 ;;
  *) exit 2 ;;
esac
`), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	f, _ := shareFixture(t, newSerialFixture(t))
	f.write("mise.toml", "[tasks]\n")
	f.commit("add mise tasks")
	c, err := config.Parse([]byte(`checks:
  web: {mise: ['web:install', 'check:web'], env: []}
  broken: {mise: [fail, 'check:web']}
stages: [{name: fast, checks: [web, broken]}]`))
	if err != nil {
		t.Fatal(err)
	}
	local := f.backend.(*Local)
	local.with = []string{"mise", "exec", "--"}
	run := func(b Backend, name, want string, pass bool) {
		t.Helper()
		check := c.Checks[name]
		job := f.unpushed(check.Run, "fast")
		job.Env = check.Env
		var out bytes.Buffer
		res, err := b.Run(t.Context(), job, &out)
		if err != nil || res.Passed() != pass || out.String() != want {
			t.Fatalf("%+v, %v: %q", res, err, out.String())
		}
	}
	run(local, "web", "web:install\ncheck:web\n", true)
	run(local, "broken", "fail\n", false)
	// Use a custom wrapper that fails before mise runs.
	local.with = []string{"false"}
	run(local, "web", "", false)
	p, address := pooled(t, f)
	worker(t, f, address, "fast=1", 1)
	run(p, "web", "web:install\ncheck:web\n", true)
}

func TestWorkerJobLogs(t *testing.T) {
	a, b := twoMachines(t)
	p, address := pooled(t, b)
	a.logger = serviceLogger(a.Trib.out, "worker")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Work(ctx, ctx, address, testPassword, map[string]int{"fast": 1}, 1, Sharing{}) }()
	job := b.unpushed(`echo private-output; echo "vet 42" >> "$TRIB_TIMINGS"; exit 1`, "fast")
	var out bytes.Buffer
	res, err := p.Run(ctx, job, &out)
	cancel()
	if workErr := <-done; workErr != nil {
		t.Fatal(workErr)
	}
	if err != nil || res.Passed() || out.String() != "private-output\n" {
		t.Fatalf("%+v, %v: %q", res, err, &out)
	}

	logs := a.said()
	if strings.Contains(logs, "private-output") || strings.Contains(logs, testPassword) {
		t.Fatal("worker logged check output or credentials")
	}
	var worker, id string
	events := []string{"worker.mixed", "worker.started", "worker.job.started", "check.completed", "worker.job.resources"}
	lines := strings.Split(strings.TrimSpace(logs), "\n")
	if len(lines) != len(events) {
		t.Fatal(logs)
	}
	for i, line := range lines {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil || record["event"] != events[i] {
			t.Fatalf("%v: %s", err, line)
		}
		switch events[i] {
		case "worker.mixed":
			if record["level"] != "warn" {
				t.Fatal(line)
			}
			continue
		case "worker.started":
			worker, _ = record["worker"].(string)
			if worker == "" || record["max_jobs"] != float64(1) {
				t.Fatal(line)
			}
			continue
		case "worker.job.started":
			id, _ = record["job_id"].(string)
		case "check.completed":
			if !strings.Contains(line, `"timings":[{"name":"vet","ms":42}]`) {
				t.Fatal(line)
			}
			if record["result"] != "failed" || record["level"] != "error" {
				t.Fatal(line)
			}
		case "worker.job.resources":
			if _, ok := record["elapsed_ms"].(float64); !ok || record["peak_jobs"] != float64(1) {
				t.Fatal(line)
			}
		}
		if id == "" || record["job_id"] != id || record["worker"] != worker || record["check"] != string(job.Check) || record["stage"] != "fast" || record["commit"] != job.Commit {
			t.Fatal(line)
		}
	}

	var watcher bytes.Buffer
	logCheckResult(jobLogger(serviceLogger(&watcher, "watcher"), job), string(job.Check), res)
	var event map[string]any
	if err := json.Unmarshal(watcher.Bytes(), &event); err != nil || event["worker"] != worker || event["job_id"] != id {
		t.Fatalf("watcher did not identify the same attempt: %s", &watcher)
	}
}

// A sign of life that comes while a job ends must not wait for ever. The simulations found that.
func TestNobodyWaitsToSpeakOnceAJobIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // it fails if anything is left waiting
		word := newFloor()
		if !word.take() {
			t.Fatal("nobody can speak")
		}
		late := make(chan bool, 2)
		go func() {
			word.close()
			late <- word.take()
		}()
		synctest.Wait() // it lets whoever speaks go on
		word.give()
		go func() { late <- word.take() }()
		for range 2 {
			if <-late {
				t.Error("somebody spoke after the end")
			}
		}
	})
}

func TestReleaseOnlyWorker(t *testing.T) {
	step := StepJob{Kind: "release", Secrets: []string{"KEY"}}.scheduled()
	check := CheckJob{Kind: "release"}.scheduled()
	offer := Offer{Take: map[string]int{"release": 1}, Steps: true, Secrets: []string{"KEY"}, Merge: []string{"diff"}}
	if !offer.trusted(step) || offer.trusted(check) || offer.merges("diff") {
		t.Fatal("scheduler must reserve the worker for release steps")
	}
	mixed := offer
	mixed.Take = map[string]int{"release": 1, "fast": 2}
	if !mixed.trusted(check) || !mixed.merges("diff") {
		t.Fatal("mixed worker lost ordinary jobs")
	}
	for name, sent := range map[string]SentJob{
		"step":           {Job: step.wire()},
		"check":          {Job: check.wire()},
		"merge":          {Question: &SentQuestion{Merge: "diff"}},
		"missing secret": {Job: StepJob{Kind: "release", Secrets: []string{"OTHER"}}.scheduled().wire()},
		"wrong stage":    {Job: StepJob{Kind: "fast"}.scheduled().wire()},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewEncoder(w).Encode(sent); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			w := workshop{offer: offer, base: server.URL, client: server.Client()}
			job, err := w.next(t.Context(), w.offer)
			if name == "step" {
				if err != nil || job == nil {
					t.Fatalf("step refused: %v", err)
				}
			} else if job != nil || err == nil || !strings.Contains(err.Error(), "release-only") {
				t.Fatalf("got %v, %v", job, err)
			}
		})
	}
}
