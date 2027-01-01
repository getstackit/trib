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
