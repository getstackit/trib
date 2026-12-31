package engine

import (
	"slices"
	"testing"
)

func TestImpactOnQueuedPasses(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", `checks:
  api: {run: "true", files: [api]}
  web: {run: "true", files: [web]}
stages: [{name: fast, checks: [api, web]}]
`)
	a.write("web/start", "base")
	a.write("api/start", "base")
	a.git("commit", "-qm", "base")
	a, b := shareFixture(t, a)
	a.git("switch", "-qc", "topic")
	a.write("api/one", "one")
	if err := a.Commit(t.Context(), CommitOptions{}, []string{"-m", "first"}); err != nil {
		t.Fatal(err)
	}
	a.handOver()
	b.git("switch", "-qc", "mine")
	b.write("api/two", "two")
	for _, paths := range [][]string{nil, {"api/two"}} {
		p, err := b.Impact(t.Context(), "main", paths)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Overlaps) > 0 || len(p.AtRisk) != 1 || p.AtRisk[0].Branch != "topic" || !slices.Equal(p.AtRisk[0].Checks, []string{"api"}) || p.Uncompared != 0 {
			t.Fatalf("independent paths %v: %+v", paths, p)
		}
	}
	// A submission without evidence has no pass to lose.
	b.git("commit", "-qm", "second")
	b.handOver()
	if p, err := a.Impact(t.Context(), "main", []string{"api/three"}); err != nil || len(p.AtRisk) > 0 || p.Uncompared != 0 {
		t.Fatalf("no pass, or our own: %+v, %v", p, err)
	}
	// Changing main may already have made the old pass unusable.
	b.git("switch", "-q", "main")
	b.write("api/three", "three")
	b.git("commit", "-qm", "update main")
	b.git("push", "-q", "origin", "main")
	if p, err := b.Impact(t.Context(), "main", []string{"api/more"}); err != nil || len(p.AtRisk) > 0 || p.Uncompared != 0 {
		t.Fatalf("stale: %+v, %v", p, err)
	}
}

func TestImpactOnCarriedEvidence(t *testing.T) {
	a, b := twoMachines(t)
	submitWithProof(t, a)
	p, err := b.Impact(t.Context(), "main", []string{"other"})
	if err != nil || len(p.AtRisk) != 1 || !slices.Equal(p.AtRisk[0].Checks, []string{"good"}) {
		t.Fatalf("pass on request: %+v, %v", p, err)
	}
	b.write("file", "conflict")
	p, err = b.Impact(t.Context(), "main", nil)
	if err != nil || len(p.AtRisk) > 0 || p.Uncompared != 1 || len(p.Overlaps) != 1 {
		t.Fatalf("conflict: %+v, %v", p, err)
	}
	p, err = b.Impact(t.Context(), "main", []string{"trib.yaml"})
	if err != nil || len(p.AtRisk) > 0 || p.Uncompared != 1 {
		t.Fatalf("settings: %+v, %v", p, err)
	}
}
