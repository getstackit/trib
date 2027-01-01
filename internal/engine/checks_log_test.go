package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestWatcherLogsChecks(t *testing.T) {
	f := newFixture(t)
	head := f.git("rev-parse", "HEAD")
	var logs bytes.Buffer
	f.logger = serviceLogger(&logs, "watcher")
	check := plannedCheck{name: "lint", kind: "fast", key: "key", Run: "echo diagnostic; exit 1", Files: []string{"trib.yaml"}}
	run := func(want error) map[string]any {
		t.Helper()
		logs.Reset()
		_, err := f.runChecks(t.Context(), head, []plannedCheck{check}, nil)
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
		var event map[string]any
		if err := json.Unmarshal(logs.Bytes(), &event); err != nil {
			t.Fatalf("%v: %s", err, logs.String())
		}
		if event["check"] != "lint" || event["stage"] != "fast" || event["commit"] != head {
			t.Fatal(event)
		}
		return event
	}

	failed := run(ErrChecksFailed)
	if failed["event"] != "check.completed" || failed["level"] != "error" || failed["result"] != "failed" || failed["job_commit"] == nil || failed["job_commit"] == head {
		t.Fatal(failed)
	}
	if got := f.said(); !strings.Contains(got, "diagnostic") || strings.Contains(got, "FAIL") {
		t.Fatal(got)
	}
	check.evidence = head
	if skipped := run(nil); skipped["event"] != "check.skipped" || skipped["evidence_commit"] != head {
		t.Fatal(skipped)
	}
	check.evidence = ""
	check.key, check.Run = "other", "true"
	if passed := run(nil); passed["event"] != "check.completed" || passed["result"] != "passed" {
		t.Fatal(passed)
	}
	if reused := run(nil); reused["event"] != "check.skipped" || reused["reason"] != "history" {
		t.Fatal(reused)
	}
}

func TestLandingCheckReasons(t *testing.T) {
	r := newRecorder(Repo{}, "main")
	work := []Request{{Branch: "a", SHA: "1"}, {Branch: "b", SHA: "2"}}
	record := func(kind EventKind, key EvidenceKey, why string) string {
		r.landingCheck(Event{Kind: kind, Stage: "fast", Check: "lint", Why: why}, work, key)
		return r.pending[len(r.pending)-1].Why
	}
	if why := record(CheckStarted, "first", ""); why != "" {
		t.Fatal(why)
	}
	record(CheckPassed, "first", "")
	work = work[1:]
	if why := record(CheckStarted, "other", ""); !strings.Contains(why, "inputs changed") {
		t.Fatal(why)
	}
	if why := record(CheckStarted, "first", ""); !strings.Contains(why, "same inputs") {
		t.Fatal(why)
	}
	if why := record(CheckStarted, "first", "another platform"); why != "another platform" {
		t.Fatal(why)
	}
	work[0].marker = "resubmitted"
	if why := record(CheckStarted, "first", ""); why != "" {
		t.Fatal(why)
	}
}

func TestTimeoutDiagnostics(t *testing.T) {
	var logs bytes.Buffer
	logCheckResult(serviceLogger(&logs, "watcher"), "test", Result{Late: time.Minute, joined: true})
	var event map[string]any
	if err := json.Unmarshal(logs.Bytes(), &event); err != nil || event["result"] != "timeout" || event["shared"] != true {
		t.Fatalf("%v: %s", err, logs.String())
	}
	for _, tc := range []struct {
		limit time.Duration
		want  string
	}{{0, "usually takes"}, {time.Minute, "trib.yaml"}} {
		c := plannedCheck{name: "test", late: time.Minute, workerSeconds: 20, Limit: tc.limit}
		e, ok := checkEvent(CheckStatus{}, CheckStatus{Name: c.name, State: CheckStateFailed, why: c.cutOff()})
		if !ok || !strings.Contains(e.String(), tc.want) {
			t.Fatal(e)
		}
	}
}
