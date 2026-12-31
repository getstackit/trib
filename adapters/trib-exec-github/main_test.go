package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

// actions is a GitHub that answers with these jobs, one after the other, and stays at the last.
type actions struct {
	mu        sync.Mutex
	refuses   int // the status for starting a run
	jobs      []string
	looked    int
	stopped   string // the job once somebody cancelled the run
	run       string // what it says about the run itself
	log       string
	logError  int
	inputs    map[string]string
	cancelled bool
}

func (a *actions) start(t *testing.T) (build, *bytes.Buffer) {
	t.Helper()
	mux := http.NewServeMux()
	handle := func(pattern string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			a.mu.Lock()
			defer a.mu.Unlock()
			h(w, r)
		})
	}
	handle("POST /actions/workflows/trib-run.yml/dispatches", func(w http.ResponseWriter, r *http.Request) {
		if a.refuses != 0 {
			http.Error(w, `{"message": "no"}`, a.refuses)
			return
		}
		var q struct {
			Ref     string
			Inputs  map[string]string
			Details bool `json:"return_run_details"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.Ref != "main" || !q.Details {
			t.Error(q, err)
		}
		a.inputs = q.Inputs
		fmt.Fprint(w, `{"workflow_run_id": 5, "html_url": "https://github.com/o/r/actions/runs/5"}`)
	})
	handle("GET /actions/runs/5/jobs", func(w http.ResponseWriter, _ *http.Request) {
		answer := a.jobs[min(a.looked, len(a.jobs)-1)]
		a.looked++
		if a.cancelled && a.stopped != "" {
			answer = a.stopped
		}
		if answer == "down" {
			http.Error(w, "{}", http.StatusBadGateway)
			return
		}
		fmt.Fprintf(w, `{"jobs": [%s]}`, answer)
	})
	handle("GET /actions/runs/5", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, a.run) })
	handle("GET /actions/jobs/9/logs", func(w http.ResponseWriter, _ *http.Request) {
		if a.logError != 0 {
			http.Error(w, a.log, a.logError)
			return
		}
		fmt.Fprint(w, a.log)
	})
	handle("POST /actions/runs/5/cancel", func(w http.ResponseWriter, _ *http.Request) {
		a.cancelled = true
		w.WriteHeader(http.StatusAccepted)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	var log bytes.Buffer
	return build{API: srv.URL, log: &log, every: time.Millisecond, slower: time.Millisecond,
		patience: time.Minute, trouble: time.Minute}, &log
}

// one is a job with a step before the check, and how that ended.
func one(status, setup, check, conclusion string) string {
	return fmt.Sprintf(`{"id": 9, "status": %q, "created_at": "2026-12-29T10:00:00Z", "started_at": "2026-12-29T10:00:07Z",
		"conclusion": "failure", "labels": ["ubuntu-latest"], "steps": [{"name": "Tools", "status": "completed", "conclusion": %q},
		{"name": "Run", "status": %q, "conclusion": %q, "started_at": "2026-12-29T10:00:20Z", "completed_at": "2026-12-29T10:01:20Z"}]}`, status, setup, check, conclusion)
}

const (
	waits   = `{"id": 9, "status": "queued", "created_at": "2026-12-29T10:00:00Z", "started_at": null}`
	failing = "\ufeff2026-12-29T10:00:00.1234567Z ##[group]Run echo \"trib: the job starts here\"\n" +
		"2026-12-29T10:00:00.1234567Z echo \"trib: the job starts here\"\n" +
		"2026-12-29T10:00:00.1234567Z ##[endgroup]\n" +
		"2026-12-29T10:00:20.1234567Z trib: the job starts here\n" +
		"2026-12-29T10:00:21.1234567Z --- FAIL: TestIt\n" +
		"2026-12-29T10:00:21.1234567Z\n" +
		"2026-12-29T10:00:22.1234567Z FAIL\n" +
		"2026-12-29T10:00:23.1234567Z ##[error]Process completed with exit code %d.\n" +
		"2026-12-29T10:00:24.1234567Z Post job cleanup.\n"
)

var question = adapter.ExecRequest{Kind: "check", Target: "main", Check: "test", Commit: "abc", Command: "go test ./...", Began: "2026-12-29T09:00:00Z"}

func TestChecksThatEnd(t *testing.T) {
	running := one("in_progress", "success", "in_progress", "")
	times := adapter.ExecAnswer{On: "linux/amd64", Queue: 7, Setup: 13, Seconds: 60}
	passed, failed, untold := times, times, times
	passed.Passed, untold.Untold = true, true
	for name, c := range map[string]struct {
		github *actions
		want   adapter.ExecAnswer
		says   string
	}{
		// The job still saves its cache.
		"passes": {&actions{jobs: []string{"", waits, running, one("in_progress", "success", "completed", "success")}, run: `{"status": "queued"}`}, passed, ""},
		"fails": {&actions{jobs: []string{running, one("in_progress", "success", "completed", "failure"), one("completed", "success", "completed", "failure")},
			log: fmt.Sprintf(failing, 1)}, failed, "--- FAIL: TestIt\n\nFAIL\n"},
		"can't tell":    {&actions{jobs: []string{one("completed", "success", "completed", "failure")}, log: fmt.Sprintf(failing, 75)}, untold, "FAIL\n"},
		"goes on after": {&actions{jobs: []string{running, "down", "down", one("completed", "success", "completed", "success")}}, passed, ""},
	} {
		t.Run(name, func(t *testing.T) {
			b, log := c.github.start(t)
			got, err := b.run(t.Context(), question)
			if err != nil || got != c.want {
				t.Errorf("%+v, %v", got, err)
			}
			if want := "It runs on GitHub Actions: https://github.com/o/r/actions/runs/5\n" + c.says; c.says != "FAIL\n" && log.String() != want {
				t.Errorf("printed %q, not %q", log, want)
			}
			if c.github.cancelled {
				t.Error("cancelled a run that was over")
			}
			if in := c.github.inputs; in["command"] != question.Command || in["commit"] != "abc" || in["fresh"] != "false" || in["began"] == "" || in["check"] != "test" {
				t.Error(in)
			}
		})
	}
}

// A check that didn't get to its end says nothing about the work.
func TestNoAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		github    *actions
		why       string
		cancelled bool
	}{
		"no workflow":       {&actions{refuses: 404}, "trib-run.yml", false},
		"no permission":     {&actions{refuses: 403}, "write access to actions", false},
		"setup fails":       {&actions{jobs: []string{one("completed", "failure", "completed", "skipped")}}, `"Tools" failed`, false},
		"somebody stops it": {&actions{jobs: []string{one("completed", "success", "completed", "cancelled")}}, "before the check was done", false},
		"broken workflow":   {&actions{jobs: []string{""}, run: `{"status": "completed", "conclusion": "startup_failure"}`}, "startup_failure", false},
		"no machine":        {&actions{jobs: []string{waits}}, "no machine", true},
		"down":              {&actions{jobs: []string{"down"}}, "502", true},
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := c.github.start(t)
			b.patience, b.trouble = 50*time.Millisecond, 50*time.Millisecond
			got, err := b.run(t.Context(), question)
			if err == nil || !strings.Contains(err.Error(), c.why) || c.github.cancelled != c.cancelled {
				t.Errorf("%+v, %v, cancelled: %v", got, err, c.github.cancelled)
			}
		})
	}
}

func TestStopsWhatTakesTooLong(t *testing.T) {
	a := actions{jobs: []string{one("in_progress", "success", "in_progress", "")}, stopped: one("completed", "success", "completed", "cancelled"),
		log: strings.Replace(failing, "Process completed with exit code %d.", "The operation was canceled.", 1)}
	b, log := a.start(t)
	q := question
	q.Limit = 0.02
	got, err := b.run(t.Context(), q)
	if err != nil || !got.Late || got.Passed || !a.cancelled || !strings.HasSuffix(log.String(), "TestIt\n\nFAIL\n") {
		t.Errorf("%+v, %v, cancelled: %v\n%s", got, err, a.cancelled, log)
	}
}

func TestCancelsWhatNobodyWants(t *testing.T) {
	a := actions{jobs: []string{one("in_progress", "success", "in_progress", "")}}
	b, _ := a.start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := b.run(ctx, question); err == nil || !a.cancelled {
		t.Error(err, a.cancelled)
	}
}

func TestPlatform(t *testing.T) {
	for labels, want := range map[string]string{
		"ubuntu-latest": "linux/amd64", "ubuntu-24.04-arm": "linux/arm64", "macos-15": "darwin/arm64", "macos-15-intel": "darwin/amd64",
		"self-hosted Linux X64": "linux/amd64", "self-hosted macOS ARM64": "darwin/arm64", "big-one": "", "windows-latest": "",
	} {
		if got := platform(strings.Fields(labels)); got != want {
			t.Errorf("%s: %q, not %q", labels, got, want)
		}
	}
}

func TestStepUsesWorkflowCredentials(t *testing.T) {
	a := &actions{jobs: []string{one("completed", "success", "completed", "failure")}, log: fmt.Sprintf(failing, 75)}
	b, log := a.start(t)
	q := question
	q.Kind, q.Stage, q.Secrets = "step", "release", []string{"TOKEN", "TAP"}
	got, err := b.run(t.Context(), q)
	if err != nil || got.Passed || !got.Untold || strings.Contains(log.String(), "FAIL") {
		t.Fatalf("step returned %+v %v", got, err)
	}
	if in := a.inputs; in["kind"] != "step" || in["stage"] != "release" || in["secret_names"] != "TOKEN,TAP" {
		t.Fatal(in)
	}
}

func TestStepWithIndeterminateExit(t *testing.T) {
	a := &actions{jobs: []string{one("completed", "success", "completed", "failure")}, log: fmt.Sprintf(failing, 75)}
	b, _ := a.start(t)
	q := question
	q.Kind = "step"
	got, err := b.run(t.Context(), q)
	if err != nil || got.Passed || !got.Untold {
		t.Fatalf("step returned %+v %v", got, err)
	}
}

func TestFailedRunWithPrivateLogs(t *testing.T) {
	const link = "https://github.com/o/r/actions/runs/5"
	const private = "private output"
	for _, kind := range []string{"check", "step"} {
		for name, c := range map[string]struct {
			log      string
			logError int
			untold   bool
			unknown  bool
		}{
			"failure":     {log: fmt.Sprintf(failing, 1)},
			"exit 75":     {log: fmt.Sprintf(failing, 75), untold: true},
			"no exit":     {log: mark + "\n" + private + "\n", unknown: true},
			"cancelled":   {log: mark + "\n" + private + "\n##[error]The operation was canceled.\n", unknown: true},
			"wrong step":  {log: private + "\n##[error]Process completed with exit code 1.\n", unknown: true},
			"unavailable": {log: `{"message": "private output"}`, logError: http.StatusBadGateway, unknown: true},
		} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				a := &actions{jobs: []string{one("completed", "success", "completed", "failure")}, log: c.log, logError: c.logError}
				b, log := a.start(t)
				b.trouble = 10 * time.Millisecond
				q := question
				q.Kind, q.Secrets = kind, []string{"TOKEN"}
				got, err := b.run(t.Context(), q)
				if got.Passed || got.Untold != c.untold || (err != nil) != c.unknown {
					t.Fatalf("%+v, %v", got, err)
				}
				if c.unknown && err.Error() != "GitHub didn't report the command's exit status, see "+link {
					t.Errorf("unexpected error %q", err)
				}
				if want := "It runs on GitHub Actions: " + link + "\n"; log.String() != want {
					t.Errorf("printed %q, want %q", log, want)
				}
			})
		}
	}
}

func TestLimitBetweenPolls(t *testing.T) {
	for _, limit := range []float64{59, 60, 0} {
		a := actions{jobs: []string{one("completed", "success", "completed", "success")}}
		b, _ := a.start(t)
		q := question
		q.Limit = limit
		got, err := b.run(t.Context(), q)
		late := limit == 59
		if err != nil || got.Late != late || got.Passed == late || got.Seconds != 60 || a.cancelled {
			t.Errorf("limit %v: %+v, %v, cancelled %v", limit, got, err, a.cancelled)
		}
	}
}

func TestLimitIncludesTimeBeforeFirstPoll(t *testing.T) {
	a := actions{jobs: []string{one("in_progress", "success", "in_progress", ""), one("completed", "success", "completed", "success")}}
	b, _ := a.start(t)
	q := question
	q.Limit, q.Secrets = 120, []string{"TOKEN"}
	a.jobs[0] = strings.Replace(a.jobs[0], "2026-12-29T10:00:20Z", time.Now().Add(-3*time.Minute).UTC().Format(time.RFC3339), 1)
	got, err := b.run(t.Context(), q)
	if err != nil || !got.Late || got.Passed || !a.cancelled || got.Seconds < 180 {
		t.Errorf("%+v, %v, cancelled %v", got, err, a.cancelled)
	}
}

func TestLimitNeedsStepTimes(t *testing.T) {
	done := one("completed", "success", "completed", "success")
	for _, job := range []string{
		strings.Replace(done, "\"2026-12-29T10:00:20Z\"", "null", 1),
		strings.Replace(done, "\"2026-12-29T10:01:20Z\"", "null", 1),
		strings.Replace(done, "10:01:20", "10:00:19", 1),
	} {
		a := actions{jobs: []string{job}}
		b, _ := a.start(t)
		q := question
		q.Limit = 59
		got, err := b.run(t.Context(), q)
		if err == nil || got.Passed || got.Late || a.cancelled {
			t.Errorf("unmeasured step: %+v, %v, cancelled %v", got, err, a.cancelled)
		}
	}
}
