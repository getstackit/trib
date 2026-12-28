package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/git"
)

func TestRecentAncestryMatchesGit(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	left := f.more("left")
	right := f.git("commit-tree", base+"^{tree}", "-p", base, "-m", "right")
	both := f.git("commit-tree", left+"^{tree}", "-p", left, "-p", right, "-m", "both")
	for _, pair := range [][2]string{{both, base}, {both, right}, {left, right}, {right, left}, {left, left}} {
		want, err := f.repo.run("merge-base", "--is-ancestor", pair[1], pair[0])
		before := gitRuns(f.repo.Dir)
		got, e := f.repo.contains(pair[0], pair[1])
		if e != nil || got != (err == nil) || gitRuns(f.repo.Dir) != before {
			t.Fatal(pair, got, e, want, err)
		}
	}
	tree := f.git("merge-tree", "--write-tree", base, left)
	before := gitRuns(f.repo.Dir)
	if got, err := f.repo.merge(base, left, "main"); err != nil || string(got) != tree || gitRuns(f.repo.Dir) != before {
		t.Fatal(got, err)
	}
	if _, err := f.repo.contains(left, strings.Repeat("f", len(left))); err == nil {
		t.Fatal("missing ancestor treated as unrelated")
	}
	if got, err := f.repo.commit(both + "^1"); err != nil || got != left {
		t.Fatal(got, err)
	}
	f.git("replace", both, right)
	if _, ok := f.repo.nearAncestor(both, left); ok {
		t.Fatal("walked a replacement commit directly")
	}
	if got, err := f.repo.commit(both + "^1"); err != nil || got != base {
		t.Fatal(got, err)
	}
}

func TestMergeSeparatesUnrelatedHistoryFromMissingObjects(t *testing.T) {
	f := newFixture(t)
	head := f.git("rev-parse", "HEAD")
	unrelated := f.git("commit-tree", "HEAD^{tree}", "-m", "another root")
	if tree, err := f.repo.merge(head, unrelated, "main"); tree != "" || !isMergeConflict(err) || err.Error() != "it shares no history with main" {
		t.Fatalf("unrelated commit: tree %q, %v", tree, err)
	}
	if tree, err := f.repo.merge(head, strings.Repeat("f", len(head)), "main"); tree != "" || err == nil || isMergeConflict(err) {
		t.Fatalf("missing commit: tree %q, %v", tree, err)
	}
}

func TestPackedRevisionReads(t *testing.T) {
	f := newFixture(t)
	head := f.more("tip")
	f.git("repack", "-ad")
	for _, args := range [][]string{
		git.Revision(head).VerifyTree(),
		git.Revision(head + "^1").VerifyCommit(),
		git.Revision(head + "^1").VerifyTree(),
		{"cat-file", "blob", head + ":trib.yaml"},
		{"rev-parse", "--verify", head + ":trib.yaml"},
		{"rev-parse", "--verify", "--quiet", head + ":trib.yaml"},
	} {
		want, err := f.repo.run(args...)
		before := gitRuns(f.repo.Dir)
		got, e := f.repo.git(args...)
		if err != nil || e != nil || got != want || gitRuns(f.repo.Dir) != before {
			t.Fatal(args, got, want, err, e)
		}
	}
}

func TestHistoryOverrideFiles(t *testing.T) {
	f := newFixture(t)
	dirs, ok := f.repo.gitDirs()
	if !ok || !f.repo.plainHistory() {
		t.Fatal("expected ordinary history")
	}
	for _, name := range []string{"shallow", "info/grafts", "refs/replace", "reftable"} {
		path := filepath.Join(dirs.Common, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0644); err != nil {
			t.Fatal(err)
		}
		if f.repo.plainHistory() != (name == "shallow" || name == "info/grafts") {
			t.Fatalf("wrong result for empty %s", name)
		}
		if err := os.WriteFile(path, []byte("override"), 0644); err != nil {
			t.Fatal(err)
		}
		if f.repo.plainHistory() {
			t.Fatalf("missed %s", name)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if !f.repo.plainHistory() {
			t.Fatalf("missed removal of %s", name)
		}
	}
}

func TestRepackedReplacementsInvalidateHistory(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	tip := f.more("new")
	f.git("pack-refs", "--all")
	for range 2 {
		if !f.repo.plainHistory() {
			t.Fatal("ordinary packed refs changed the history")
		}
	}
	f.git("replace", tip, base)
	f.git("pack-refs", "--all")
	dirs, _ := f.repo.gitDirs()
	if f.repo.answers().noPackedReplacements(filepath.Join(dirs.Common, "packed-refs")) {
		t.Fatal("missed a packed replacement")
	}
}

func BenchmarkPackedRefsGuard(b *testing.B) {
	r := Repo{Dir: b.TempDir()}
	if _, err := r.run("init", "-q"); err != nil {
		b.Fatal(err)
	}
	var refs strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&refs, "%040x refs/remotes/origin/long-branch-name-%06d\n", i+1, i)
	}
	if err := os.WriteFile(filepath.Join(r.Dir, ".git", "packed-refs"), []byte(refs.String()), 0644); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if !r.plainHistory() {
			b.Fatal("ordinary packed refs changed the history")
		}
	}
}

func TestHistoryContains(t *testing.T) {
	first, last, other := strings.Repeat("1", 40), strings.Repeat("2", 40), strings.Repeat("3", 40)
	log := first + "\ntree\n" + other + "\n\x00\n" + last + "\nmessage\n" + other + "\n\x00"
	if !historyContains(log, first) || !historyContains(log, last) || historyContains(log, other) {
		t.Fatal("only a commit at the start of an entry should match")
	}
	if historyContains(first+"0\n", first) || historyContains("", first) {
		t.Fatal("matched an incomplete entry")
	}
}

func BenchmarkHistoryContains(b *testing.B) {
	id := strings.Repeat("b", 40)
	entry := strings.Repeat("a", 40) + "\n" + strings.Repeat("x", 1024) + "\n\x00\n"
	log := strings.Repeat(entry, mostPast-1) + id + "\nlast\n\x00"
	for b.Loop() {
		if !historyContains(log, id) {
			b.Fatal("missing commit")
		}
	}
}
