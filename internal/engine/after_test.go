package engine

import (
	"strings"
	"testing"
)

func TestAfterRequiresEarlierLanding(t *testing.T) {
	a, b := twoMachines(t)
	a.work("first", "one", "")
	tip := a.git("rev-parse", "HEAD")
	a.handOver()
	a.work("second", "two", "")
	m := marker{name: "second", branch: "second", head: a.git("rev-parse", "HEAD"), title: "later", after: tip + " first"}
	if _, err := a.publishRequest(t.Context(), "main", m); err != nil {
		t.Fatal(err)
	}
	b.mustTick()
	q := a.queued()
	if len(q.Landed) != 1 || q.Landed[0].Branch != "first" || len(q.Requests) != 1 || q.Requests[0].After != m.after {
		t.Fatalf("%+v", q)
	}
	b.mustTick()
	if q = a.queued(); len(q.Landed) != 2 || q.Landed[0].Branch != "second" {
		t.Fatalf("%+v", q)
	}
	for _, bad := range []string{"", tip + " first\nTrib-After: " + tip + " first", strings.Repeat("f", 40) + " first"} {
		if b.repo.waitForCommit(a.remoteMain(), Request{After: readAfter(afterTrailer + ": " + bad)}) == nil {
			t.Errorf("ignored %q", bad)
		}
	}
}
