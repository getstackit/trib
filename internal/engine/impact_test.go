package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestImpactOfPlannedFiles(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", `checks:
  web: {run: "true", files: [web, "!web/out"]}
  api: {run: "true", files: ["api/**"]}
  all: "true"
ignore: [docs]
stages: [{name: fast, checks: [web, api, all]}]
adapters: {forge: test}
approval: [api, "!api/public"]
`)
	a.write("web/start", "web")
	a.write("api/start", "api")
	a.git("commit", "-qm", "base")
	a, b := shareFixture(t, a)
	const file = "api/new\nendpoint"
	b.work("also", file, "work")
	b.handOver()
	a.write("web/start", "staged")
	before := a.git("write-tree")
	p, err := a.Impact(t.Context(), "main", []string{file, "web/out/tmp", "api/public/readme", "docs/notes"})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Planned || !p.ReviewPulls || !slices.Equal(p.Approval, []string{file}) || len(p.Checks) != 3 || p.Checks[0].Affected || !p.Checks[1].Affected || !p.Checks[2].Affected {
		t.Fatalf("planned files: %+v", p)
	}
	if len(p.Overlaps) != 1 || p.Overlaps[0].Branch != "also" || !slices.Equal(p.Overlaps[0].Shared, []string{file}) || len(p.Overlaps[0].Conflicts) != 0 {
		t.Fatalf("overlaps: %+v", p.Overlaps)
	}
	p, err = a.Impact(t.Context(), "main", []string{"docs/new"})
	if err != nil || slices.ContainsFunc(p.Checks, func(c ImpactCheck) bool { return c.Affected || c.Reuse != "" }) {
		t.Fatalf("ignored: %+v, %v", p, err)
	}
	if _, err := a.Impact(t.Context(), "main", []string{"../file"}); err == nil {
		t.Fatal("accepted a path outside the repository")
	}
	if a.git("write-tree") != before || len(a.queued().Requests) != 1 {
		t.Fatal("changed the index or queue")
	}
}

func TestImpactOfStagedTree(t *testing.T) {
	a, b := twoMachines(t)
	b.work("theirs", "shared", "theirs")
	b.handOver()
	a.work("ours", "committed", "one")
	a.write("shared", "ours")
	if err := os.WriteFile(filepath.Join(a.repo.Dir, "shared"), []byte("theirs"), 0644); err != nil {
		t.Fatal(err)
	}
	head, tree := a.git("rev-parse", "HEAD"), a.git("write-tree")
	preview := func() *ImpactPreview {
		t.Helper()
		p, err := a.Impact(t.Context(), "main", nil)
		if err != nil {
			t.Fatal(err)
		}
		if p.Planned || !slices.Equal(p.Files, []string{"committed", "shared"}) || len(p.Checks) != 1 || !p.Checks[0].Affected || len(p.Overlaps) != 1 || !slices.Equal(p.Overlaps[0].Conflicts, []string{"shared"}) {
			t.Fatalf("staged work: %+v", p)
		}
		return p
	}
	if p := preview(); p.Checks[0].Reuse != "" || a.runs() != 0 {
		t.Fatalf("unexpected pass: %+v", p)
	}
	if err := a.Check(t.Context(), CommitOptions{}); err != nil {
		t.Fatal(err)
	}
	if p := preview(); p.Checks[0].Reuse != "local" || a.runs() != 1 {
		t.Fatalf("missing local pass: %+v", p)
	}
	if a.git("write-tree") != tree || a.git("rev-parse", "HEAD") != head {
		t.Fatal("changed the index or branch")
	}
	if err := a.Commit(t.Context(), CommitOptions{}, []string{"-m", "two"}); err != nil {
		t.Fatal(err)
	}
	if p := preview(); p.Checks[0].Reuse != a.git("rev-parse", "HEAD") {
		t.Fatalf("missing evidence: %+v", p)
	}
}

func TestImpactApprovalUsesTarget(t *testing.T) {
	a, _ := withForge(t, "approval: [\"!docs\", \"!trib.yaml\"]\n")
	a.write("trib.yaml", strings.Split(a.git("show", "HEAD:trib.yaml"), "approval:")[0])
	a.write("docs/readme", "")
	a.write("deploy", "")
	p, err := a.Impact(t.Context(), "main", nil)
	if err != nil || !slices.Equal(p.Approval, []string{"deploy", "trib.yaml"}) {
		t.Fatalf("approval: %+v, %v", p, err)
	}
}
