package engine

import (
	"strings"
	"testing"
	"time"
)

func TestRequestEvidenceSurvivesLanding(t *testing.T) {
	a, b := twoMachines(t)
	a.work("topic", "file", "ok")
	head := a.git("rev-parse", "HEAD")
	config, err := a.repo.config(head)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := a.planChecks(config, config.Stages[0], head, nil)
	if err != nil {
		t.Fatal(err)
	}
	proof := trailer("good", checks[0].key, time.Second, thisPlatform)
	if err := a.publishRequest(t.Context(), "main", marker{head: head, name: "topic", branch: "topic", title: "plain"}, proof+"\n"); err != nil {
		t.Fatal(err)
	}
	if q := b.queued().Requests[0]; len(q.FromRequest) != 1 || len(q.Unproven) != 0 {
		t.Fatalf("missing queued evidence: %+v", q)
	}
	b.mustTick()
	if a.runs() != 0 {
		t.Fatal("repeated local check")
	}
	if !strings.Contains(b.git("log", "-1", "--format=%B", b.remoteMain()), proof+" via=request") {
		t.Fatal("lost evidence at landing")
	}
	p, err := b.Prove(t.Context(), "main", b.remoteMain())
	if err != nil || !p.Checks[0].FromRequest {
		t.Fatal(p, err)
	}
}

func TestRequestEvidenceMatchesMerge(t *testing.T) {
	a, b := twoMachines(t)
	a.work("topic", "file", "ok")
	head := a.git("rev-parse", "HEAD")
	config, err := a.repo.config(head)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := a.planChecks(config, config.Stages[0], head, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.decide()
	c := checks[0]
	for _, e := range []evidence{
		{key: "stale", check: c.name, on: thisPlatform},
		{key: c.key, check: c.name, on: "other/cpu"},
		{key: c.key, check: c.name, on: thisPlatform, muted: []string{"expired"}},
		{key: c.key, check: c.name},
	} {
		b.requestProof(&c, []Request{{marker: head, proofs: []evidence{e}}})
		if c.evidence != "" {
			t.Fatal("accepted", e)
		}
	}
}
