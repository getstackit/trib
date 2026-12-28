package engine

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestConflictPreview(t *testing.T) {
	a, b := twoMachines(t)
	const file = "two\nlines"
	a.write("shared", "one\ntwo\nthree\nfour\nfive\n")
	a.git("commit", "-qm", "common")
	a.git("push", "-q", "origin", "main")
	a.onTop("parent", "main", "base")
	a.git("switch", "-qc", "mine")
	a.write(file, "mine")
	a.write("shared", "mine\ntwo\nthree\nfour\nfive\n")
	a.git("commit", "-qm", "mine")
	a.write("staged", "leave me alone")
	before := a.git("write-tree")
	head := a.git("rev-parse", "HEAD")
	b.work("theirs", file, "theirs")
	b.write("shared", "one\ntwo\nthree\nfour\ntheirs\n")
	b.git("commit", "-qam", "also change shared")
	b.handOver()
	b.onTop("active", "origin/main", file)
	b.write(file, "active")
	b.git("commit", "-qm", "change active")
	b.git("push", "-q", "origin", "active")
	p, err := a.Conflicts(t.Context(), "main")
	if err != nil {
		t.Fatal(err)
	}
	if p.Head != head || len(p.Against) != 4 {
		t.Fatalf("%+v", p)
	}
	for _, c := range p.Against {
		switch c.Branch {
		case "parent", "origin/main":
			if len(c.Conflicts)+len(c.Shared) != 0 {
				t.Errorf("inherited change: %+v", c)
			}
		case "theirs":
			if !slices.Equal(c.Conflicts, []string{file}) || !slices.Equal(c.Shared, []string{"shared"}) {
				t.Errorf("queued: %+v", c)
			}
		case "active":
			if !slices.Equal(c.Conflicts, []string{file}) {
				t.Errorf("active: %+v", c)
			}
		default:
			t.Errorf("unexpected %+v", c)
		}
	}
	if a.git("write-tree") != before || a.git("rev-parse", "HEAD") != head || len(a.queued().Requests) != 1 {
		t.Fatal("preview changed the index, HEAD or queue")
	}
	b.mustTick()
	p, err = a.Conflicts(t.Context(), "main")
	if err != nil {
		t.Fatal(err)
	}
	target := p.Against[0]
	if target.Branch != "origin/main" || !slices.Contains(target.Conflicts, file) || !slices.Contains(target.Shared, "shared") {
		t.Fatalf("target: %+v", target)
	}
}

func TestConflictPreviewOnDetachedHead(t *testing.T) {
	a := newFixture(t)
	a.git("switch", "--detach", "-q")
	p, err := a.Conflicts(t.Context(), "main")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Against) != 1 || len(p.Against[0].Conflicts) != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestConflictPreviewRecommendsRestackAfterParentMoves(t *testing.T) {
	a, b := stackedOn(t, "test")
	a.onTop("base", "origin/main", "one")
	a.onTop("top", "base", "two")
	b.says(`{"branches":[{"name":"top","on":"base"}]}`)
	a.handOver()
	b.mustTick()
	a.git("switch", "-q", "base")
	a.write("three", "")
	a.git("commit", "-qm", "extend base")
	a.git("push", "-q", "origin", "base")
	a.git("switch", "-q", "top")
	p, err := a.Conflicts(t.Context(), "main")
	if err != nil {
		t.Fatal(err)
	}
	if p.Restack != "base" {
		t.Fatalf("%+v", p)
	}
}

func TestConflictPreviewOmitsInheritedConflicts(t *testing.T) {
	a, b := twoMachines(t)
	b.work("other", "old", "other")
	b.git("push", "-q", "origin", "other")
	a.write("old", "main")
	a.git("commit", "-qm", "change on main")
	a.git("push", "-q", "origin", "main")
	a.onTop("mine", "main", "mine")
	p, err := a.Conflicts(t.Context(), "main")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range p.Against {
		if len(c.Conflicts)+len(c.Shared) != 0 {
			t.Fatalf("inherited change: %+v", c)
		}
	}
}

func TestBatchConflictWarnings(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	const path = "two\nlines"
	tip := func(branch string) string {
		t.Helper()
		f.git("switch", "-qc", branch, base)
		f.write(path, branch)
		f.write("other", branch)
		f.git("commit", "-qm", branch)
		return f.git("rev-parse", "HEAD")
	}
	head, left, right := tip("mine"), tip("left"), tip("right")
	against := []ConflictComparison{{SHA: base}, {SHA: left}, {SHA: head}, {SHA: right}}
	// Git 2.38 can compare individual pairs but may lack --stdin.
	_, unsupported := f.repo.commands().Input(t.Context(), base+" "+head+"\n", "merge-tree", "--write-tree", "--stdin")
	before := gitRuns(f.repo.Dir)
	if err := f.repo.compareAll(t.Context(), head, against, false); err != nil {
		t.Fatal(err)
	}
	// One batch plus a diff to rule out inherited conflicts.
	if n := gitRuns(f.repo.Dir) - before; unsupported == nil && n != 2 {
		t.Errorf("ran %d Git commands, want 2", n)
	}
	for _, c := range against {
		want := ConflictComparison{SHA: c.SHA}
		if err := want.compare(t.Context(), f.repo, head, false); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(c.Conflicts, want.Conflicts) {
			t.Errorf("batch = %+v, individual = %+v", c, want)
		}
	}

	unrelated := f.git("commit-tree", "HEAD^{tree}", "-m", "separate root")
	against = []ConflictComparison{{SHA: base}, {SHA: left}, {SHA: unrelated}}
	if err := f.repo.compareAll(t.Context(), head, against, false); err != nil {
		t.Fatal(err)
	}
	if !against[2].Unrelated || !slices.Equal(against[1].Conflicts, []string{"other", path}) {
		t.Errorf("fallback = %+v", against)
	}
}

func TestBatchWaitingMerges(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	a, b := f.more("a"), f.more("b")
	f.write("c", "work")
	f.git("commit", "-qm", "add c")
	c := f.git("rev-parse", "HEAD")
	f.git("switch", "-qc", "other", base)
	f.write("c", "collision")
	f.git("commit", "-qm", "overlap")
	head := f.git("rev-parse", "HEAD")
	_, unsupported := f.repo.commands().Input(t.Context(), head+" "+a+"\n", "merge-tree", "--write-tree", "--stdin")
	l := &lander{Trib: f.Trib, branch: "main"}
	before := gitRuns(f.repo.Dir)
	if err := l.refuseConflicts(head, []Request{{SHA: a}, {SHA: c}, {SHA: b}}, nil); err != nil {
		t.Fatal(err)
	}
	if n := gitRuns(f.repo.Dir) - before; unsupported == nil && n != 2 {
		t.Fatalf("want one batch and one conflict, got %d calls", n)
	}
	if !l.fits[a] || !l.fits[b] || l.fits[c] || len(l.report.Returned) != 1 || l.report.Returned[0].Request != RequestID(c) {
		t.Fatal(l.fits, l.report.Returned)
	}
}

func TestAncestorConflictWarning(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	head := f.more("first")
	next := f.more("next")
	check := func(tip string, wantGit bool) {
		t.Helper()
		comparison := []ConflictComparison{{SHA: base}}
		before := gitRuns(f.repo.Dir)
		if err := f.repo.compareAll(t.Context(), tip, comparison, false); err != nil {
			t.Fatal(err)
		}
		if (gitRuns(f.repo.Dir) > before) != wantGit || len(comparison[0].Conflicts) > 0 || comparison[0].Unrelated {
			t.Fatal(tip, comparison, wantGit)
		}
	}
	check(base, false)
	check(head, false)
	check(next, false)
	f.git("replace", next, head)
	check(next, true)
}

func BenchmarkAncestorConflictWarning(b *testing.B) {
	r := Repo{Dir: b.TempDir()}
	if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
		b.Fatal(err)
	}
	if err := firstCheckout(b.Context(), r, []byte("settings\n")); err != nil {
		b.Fatal(err)
	}
	base, err := r.run("rev-parse", "HEAD")
	if err != nil {
		b.Fatal(err)
	}
	tip, err := r.run("commit-tree", "HEAD^{tree}", "-p", base, "-m", "new")
	if err != nil {
		b.Fatal(err)
	}
	for _, method := range []string{"git", "walk"} {
		b.Run(method, func(b *testing.B) {
			against := []ConflictComparison{{SHA: base}}
			for b.Loop() {
				var err error
				if method == "git" {
					err = against[0].compare(b.Context(), r, tip, false)
				} else {
					err = r.compareAll(b.Context(), tip, against, false)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
