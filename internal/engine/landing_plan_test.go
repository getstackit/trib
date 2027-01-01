package engine

import (
	"slices"
	"strings"
	"testing"
)

func TestLandingRequirementsAcrossAttempts(t *testing.T) {
	_, b, g, work := grouping(t, parts+"  - {name: live, environment: https://live.example, checks: [web]}\n", "web/change")
	head := b.git("rev-parse", "origin/main")
	m := merging{lander: g.lander, head: head}
	q := work[0]
	if err := m.add(q); err != nil {
		t.Fatal(err)
	}
	chosen := chosenWork{head: head, batch: m.merges}
	g.stage = "fast"
	g.report.Risks = map[string]Risk{q.SHA: {Checks: []string{"missing"}}}

	// A group leaves the explanation to the landing. The same work cannot
	// jump ahead even if every check in the stage has evidence.
	if err := g.start(m); err != nil || !slices.Equal(g.alone, []string{q.SHA}) || len(g.running) != 0 {
		t.Fatalf("set aside %v, started %d groups: %v", g.alone, len(g.running), err)
	}
	o := overtaking{lander: g.lander, head: head}
	if candidate, err := o.with(head, q, nil); candidate != nil || err != nil {
		t.Fatalf("overtaking candidate %v, error %v", candidate, err)
	}
	a := &attempt{head: head}
	plan, err := g.planLanding(chosen, a)
	failed, ok := a.outcome.(*failedLanding)
	if plan != nil || err != nil || !ok || !strings.Contains(failed.why, "missing") {
		t.Fatalf("missing risk check: plan %v, outcome %+v, error %v", plan, a.outcome, err)
	}

	// Choosing a deployed stage is the watcher's mistake.
	g.report.Risks = nil
	g.stage = "live"
	a = &attempt{head: head}
	plan, err = g.planLanding(chosen, a)
	if plan != nil || a.outcome != nil || err == nil || !strings.Contains(err.Error(), "live checks what is running") {
		t.Fatalf("environment stage: plan %v, outcome %+v, error %v", plan, a.outcome, err)
	}
}
