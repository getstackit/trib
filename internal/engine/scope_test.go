package engine

import "testing"

func TestScopeSurvivesLanding(t *testing.T) {
	a, b := twoMachines(t)
	a.work("feature", "new", "")
	m := marker{branch: "feature", name: "feature", title: "new", head: a.git("rev-parse", "HEAD"), scope: "checkout-42"}
	if _, err := a.publishRequest(t.Context(), "main", m); err != nil {
		t.Fatal(err)
	}
	if q := b.queued(); len(q.Requests) != 1 || q.Requests[0].Scope != m.scope {
		t.Fatalf("%+v", q.Requests)
	}
	b.mustTick()
	if q := a.queued(); len(q.Landed) == 0 || q.Landed[0].Scope != m.scope {
		t.Fatalf("%+v", q.Landed)
	}
	for _, bad := range []string{"bad name", "bad,scope", "bad\nTrib-Agent: other"} {
		m.scope = bad
		if _, err := a.requestCommit(t.Context(), "main", m); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}
