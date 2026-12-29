package engine

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/engine/scheduler"
)

func TestWorkerJobCompatibility(t *testing.T) {
	const legacy = `{"id":"id","since":"reset","doubts":true,"calls":true,"job":{"Check":"unit","Command":"test","Commit":"abc","Files":["src"],"Keep":true,"Once":true,"Forget":true,"Env":%s,"Kind":"fast","Rank":2,"Aside":true%s}}`
	for _, tc := range []struct {
		name      string
		envJSON   string
		inherits  bool
		limitJSON string
		limit     time.Duration
	}{
		{name: "empty environment", envJSON: "[]"},
		{name: "inherited environment with limit", envJSON: "null", inherits: true, limitJSON: `,"Limit":1500000000`, limit: 1500 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire := fmt.Sprintf(legacy, tc.envJSON, tc.limitJSON)
			var sent SentJob
			if err := json.Unmarshal([]byte(wire), &sent); err != nil {
				t.Fatal(err)
			}

			j := sent.execution()
			if j.Check != CheckName("unit") || j.Kind != StageName("fast") ||
				j.Priority != (scheduler.Priority{Rank: 2, Aside: true}) || j.Limit != tc.limit || j.Since != "reset" {
				t.Fatalf("decoded job: %+v", j)
			}
			if (j.Env == nil) != tc.inherits || len(j.Env) != 0 {
				t.Fatalf("decoded environment: %#v", j.Env)
			}

			j.Urgent, j.Behind, j.Beside, j.Quick = true, true, true, true
			j.TypicalSeconds = 12
			j.Turn = func(Turn) {}
			j.Hurry = make(chan struct{})
			check, ok := j.check()
			if !ok {
				t.Fatal("decoded a check as a step")
			}
			check.Doubt = func([]byte, time.Duration) {}
			j = check.scheduled()
			j.Tape = new(Tape)
			j.Since, j.scratch, j.slot = "local reset", "scratch", "slot"

			sent.Job = j.wire()
			got, err := json.Marshal(sent)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != wire {
				t.Fatalf("encoded job:\n got %s\nwant %s", got, wire)
			}
		})
	}
}

func TestWorkerJobAlternatives(t *testing.T) {
	check := CheckJob{Check: "tests", Command: "test", Commit: "abc", Kind: "fast", Keep: true, Once: true, Forget: true,
		Tests: "junit.xml", Muted: []string{"flaky"}, Began: time.Unix(1, 0)}.scheduled()
	step := StepJob{Check: "deploy", Command: "publish", Commit: "def", Kind: "release", Stage: "production",
		Secrets: []string{"TOKEN"}, Gives: []string{"version"}}.scheduled()
	for _, original := range []Job{check, step} {
		sent := SentJob{Job: original.wire()}
		if got := sent.execution(); !reflect.DeepEqual(got, original) {
			t.Fatalf("round trip: got %+v, want %+v", got, original)
		}
	}

	// A worker might receive fields meant for the other kind of job.
	mixed := SentJob{Job: check.wire(), Doubts: true}
	mixed.Job.Secrets, mixed.Job.Gives = []string{"TOKEN"}, []string{"version"}
	if got := mixed.execution(); got.isStep() || !reflect.DeepEqual(got, check) {
		t.Fatalf("a check accepted step settings: %+v", got)
	}
	mixed.Job.Step = true
	got := mixed.execution()
	if c, ok := got.check(); ok || c.Command != "" {
		t.Fatalf("step available for retry: %+v", c)
	}
	w := got.wire()
	if !w.Step || w.Keep || w.Once || w.Forget || w.Tests != "" || len(w.Muted) > 0 ||
		!slices.Equal(w.Secrets, mixed.Job.Secrets) || !slices.Equal(w.Gives, mixed.Job.Gives) {
		t.Fatalf("step accepted check settings or lost its inputs: %+v", w)
	}
}

func TestWorkerResultCompatibility(t *testing.T) {
	const legacy = `{"Passed":%t,"Twice":%t,"Late":0,"First":"","Note":"","Queue":0,"Setup":0,"Run":123}`
	var result Result
	for _, tc := range []struct {
		passed, twice bool
		want          jobOutcome
	}{
		{true, false, jobPassed},
		{false, true, jobFailedTwice},
		{false, false, jobFailed},
	} {
		wire := fmt.Sprintf(legacy, tc.passed, tc.twice)
		if err := json.Unmarshal([]byte(wire), &result); err != nil {
			t.Fatal(err)
		}
		if result.outcome != tc.want || result.Run != 123 {
			t.Fatalf("decoded %s as %+v", wire, result)
		}
		got, err := json.Marshal(result)
		if err != nil || string(got) != wire {
			t.Fatalf("round trip of %s: %s, %v", wire, got, err)
		}
	}
	result = Result{outcome: jobPassed}
	if err := json.Unmarshal([]byte(fmt.Sprintf(legacy, true, true)), &result); err == nil || result.Passed() {
		t.Fatalf("conflicting worker flags: %+v, %v", result, err)
	}
}
