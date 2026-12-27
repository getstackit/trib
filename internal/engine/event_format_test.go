package engine

import (
	"reflect"
	"testing"
	"time"
)

func TestHotfixEventShowsReasonOnce(t *testing.T) {
	event := Event{
		Kind: HotfixLanded, Stage: "production", Commit: "123456789", Title: "restore service",
		Checks: []string{"slow", "slower"}, Why: "users\nare waiting",
	}
	want := "production: hotfix 12345678 can go there: restore service, without slow, slower: users are waiting"
	if got := event.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestUnknownEventDoesNotCountAsAResult(t *testing.T) {
	e := Event{Kind: "future", Check: "test", Seconds: 5}
	if _, ok := e.CheckStatus(); ok || e.Kind.ranCheck() || failedRun("future") {
		t.Fatal("unrecognized result was counted")
	}
}

func TestCheckEvents(t *testing.T) {
	for _, c := range []struct {
		was, now CheckStatus
		want     Event
	}{
		{CheckStatus{}, CheckStatus{State: "passed", Evidence: "abc"}, Event{Kind: CheckSkipped, Evidence: "abc"}},
		{CheckStatus{State: "waiting"}, CheckStatus{State: "passed", Reused: true}, Event{Kind: CheckSkipped}},
		{CheckStatus{State: "running"}, CheckStatus{State: "failed", Seconds: 2}, Event{Kind: CheckFailed, Seconds: 2}},
		{CheckStatus{State: "running"}, CheckStatus{State: "passed", Seconds: 3}, Event{Kind: CheckPassed, Seconds: 3}},
		// It is tried again, so the time is about the try before.
		{CheckStatus{State: "failed", Seconds: 3}, CheckStatus{State: "running", Seconds: 3}, Event{Kind: CheckStarted}},
	} {
		got, _ := checkEvent(c.was, c.now)
		status, ok := got.CheckStatus()
		if !ok || status.State != c.now.State || status.Evidence != c.now.Evidence || status.Reused != c.now.Reused || status.Seconds != c.want.Seconds {
			t.Errorf("read back %+v from %+v", status, got)
		}
		if got.Kind.ranCheck() != (c.want.Seconds > 0) {
			t.Errorf("wrong worker accounting for %s", got.Kind)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v is %+v, want %+v", c.now, got, c.want)
		}
	}
	started := time.Now().Add(-5 * time.Minute)
	ran := CheckStatus{Name: "test", State: "running", Started: &started}
	got, _ := checkEvent(ran, CheckStatus{Name: "test", State: "waiting", lost: Turn{Worker: "w1", Why: "its worker went quiet"}})
	if status, ok := got.CheckStatus(); !ok || status.State != CheckStateWaiting || got.Kind.ranCheck() {
		t.Errorf("read back %+v from %+v", status, got)
	}
	got.Stage = "fast"
	if got, want := got.String(), "fast: test was interrupted after 5m0s on w1: its worker went quiet"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Something else failed, so it doesn't run again.
	got, _ = checkEvent(ran, CheckStatus{Name: "test", State: "waiting", why: "vet failed"})
	got.Stage = "fast"
	if got, want := got.String(), "fast: test was stopped after 5m0s: vet failed"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := (Event{Kind: CheckSkipped, Stage: "fast", Check: "vet"}).String(); got != "fast: vet skipped, it passed on the same files before" {
		t.Error(got)
	}
}
