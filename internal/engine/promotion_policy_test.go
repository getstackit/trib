package engine

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRepeatPromotion(t *testing.T) {
	now := time.Unix(10000, 0)
	want := Ask{From: "old", Commit: "new", With: map[string]string{"version": "one"}, Time: now}
	var rep PromotionReport
	for _, tc := range []struct {
		name   string
		change func(*Ask)
		id     string
	}{
		{"just fresh", func(a *Ask) { a.Time = now.Add(-AskFresh) }, "id"},
		{"expired", func(a *Ask) { a.Time = now.Add(-20 * time.Minute) }, ""},
		{"future", func(a *Ask) { a.Time = now.Add(AskFresh + time.Second) }, ""},
		{"different base", func(a *Ask) { a.From = "other" }, ""},
		{"different target", func(a *Ask) { a.Commit = "other" }, ""},
		{"different answer", func(a *Ask) { a.With = map[string]string{"version": "two"} }, ""},
	} {
		previous := want
		tc.change(&previous)
		if got := rep.resume("id", previous, want); got != tc.id {
			t.Errorf("%s: resumed %q, want %q", tc.name, got, tc.id)
		}
	}
	old := want
	old.Time = now.Add(-time.Hour)
	rep.Past = []Promotion{{Ask: old, ID: "accepted", State: PromotionStateDeploying}}
	if got := rep.resume("accepted", old, want); got != "accepted" {
		t.Fatal("restarted an accepted deployment after the request expired")
	}
	rep.record(Promotion{ID: "refused", State: PromotionStateRefused, Ended: &now})
	if got := rep.resume("refused", want, want); got != "accepted" {
		t.Fatal("a refusal hid the active deployment")
	}
}

func TestPromotionChecksBelongToTheRunningCommit(t *testing.T) {
	p := Promotion{ID: "asked", From: "old", Commit: "new", State: PromotionStateDone}
	s := &StageSnapshot{Name: "live", State: StageStateFailed, Environment: &EnvironmentSnapshot{Running: "old", Promotions: []Promotion{p}}}
	var out strings.Builder
	progress := &pollProgress{out: &out}
	if done, err := p.verification(s, progress); done || err != nil || strings.Contains(out.String(), "to go back") {
		t.Fatalf("tag still behind: %v, %v, %s", done, err, out.String())
	}
	for _, running := range []string{"newer", "old"} {
		out.Reset()
		s.Environment.Running = running
		s.Environment.Promotions = []Promotion{{ID: "later", Commit: running, State: PromotionStateDone}, p}
		if done, err := p.verification(s, progress); !done || err == nil || errors.Is(err, ErrChecksFailed) || !strings.Contains(err.Error(), "now runs "+running) || strings.Contains(out.String(), "to go back") {
			t.Fatalf("later deployment of %s: %v, %v, %s", running, done, err, out.String())
		}
	}
	s.Environment.Running = "new"
	s.Environment.Promotions = []Promotion{p}
	if done, err := p.verification(s, progress); !done || !errors.Is(err, ErrChecksFailed) || !strings.Contains(out.String(), "trib promote -from new live old") {
		t.Fatalf("own failure: %v, %v, %s", done, err, out.String())
	}
}
