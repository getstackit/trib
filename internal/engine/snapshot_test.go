package engine

import (
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

func TestSnapshotSuppliesFixStatesForOlderReports(t *testing.T) {
	f := newFixture(t)
	head := f.git("rev-parse", "HEAD")
	searches := []SearchStatus{
		{Check: "searching"},
		{Check: "manual", Culprit: head},
		{Check: "trying", Culprit: head, Fix: "trying without it"},
		{Check: "reverting", Culprit: head, Fix: "reverting it"},
		{Check: "reverted", Culprit: head, Fix: "reverted in " + short(head)},
		{Check: "blocked", Culprit: head, Fix: "not reverted, because the check fails without it too"},
		{Check: "future", Culprit: head, Fix: "a different description"},
		{Check: "typed", Culprit: head, FixState: SearchFixBlocked, Fix: "a different description"},
	}
	rep := Report{Target: head, State: "failed", Updated: time.Now(), Searches: searches}
	if err := f.repo.publish(t.Context(), protocol.Live+"fast", asJSON(t, rep), false); err != nil {
		t.Fatal(err)
	}
	got := f.see().Searches
	want := []SearchFixState{"", SearchFixManual, SearchFixTrying, SearchFixReverting, SearchFixReverted, SearchFixBlocked, "", SearchFixBlocked}
	if len(got) != len(want) {
		t.Fatalf("snapshot searches = %+v", got)
	}
	for i, state := range want {
		if got[i].FixState != state || got[i].Fix != searches[i].Fix {
			t.Errorf("snapshot search = %+v, want state %q and text %q", got[i], state, searches[i].Fix)
		}
	}
}

func TestSnapshotRefreshesDisproofs(t *testing.T) {
	f := newFixture(t)
	key := evidenceKey(f.git("rev-parse", "HEAD^{tree}"), f.command())
	f.git("commit", "--allow-empty", "-qm", "passed", "-m", trailer("good", key, time.Second, ""))
	head := f.git("rev-parse", "HEAD")
	wrong := []Disproof{{Check: "good", Key: key, Commit: head}}
	for _, step := range []struct {
		report Report
		want   string
	}{
		{Report{}, head},
		{Report{Disproved: wrong}, ""},
		{Report{}, head},
	} {
		if err := f.repo.publish(t.Context(), protocol.Live+"fast", asJSON(t, step.report), false); err != nil {
			t.Fatal(err)
		}
		if got := f.see().Checks[0].Evidence; got != step.want {
			t.Fatalf("evidence = %q, want %q", got, step.want)
		}
	}
}

func TestSnapshotRefreshesDeployment(t *testing.T) {
	f, _, _, _, head := withDeploys(t)
	f.git("tag", "env/production", head)
	f.git("tag", "confidence/staging", head)
	ref := protocol.Done + "production"
	rep := PromotionReport{Past: make([]Promotion, recentPromotions+1)}
	for _, state := range []PromotionState{PromotionStateDeploying, PromotionStateDone} {
		rep.Past[0] = Promotion{Commit: head, State: state}
		if err := f.repo.publish(t.Context(), ref, asJSON(t, rep), false); err != nil {
			t.Fatal(err)
		}
		s, err := f.snapshot("main", "refs/heads/main", false)
		if err != nil {
			t.Fatal(err)
		}
		stage := s.Stages[2]
		if (stage.Waiting != "") != (state == PromotionStateDeploying) {
			t.Fatalf("deployment %s, waiting %q", state, stage.Waiting)
		}
		got := stage.Environment.Promotions
		if len(got) != recentPromotions || got[0].State != state {
			t.Fatalf("deployment %s, got %d promotions", state, len(got))
		}
	}
}
