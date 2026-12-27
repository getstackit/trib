package engine

import (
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
	if got, why, err := f.repo.merge(base, left, "main"); err != nil || why != "" || got != tree || gitRuns(f.repo.Dir) != before {
		t.Fatal(got, why, err)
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

func TestPackedRevisionReads(t *testing.T) {
	f := newFixture(t)
	head := f.more("tip")
	f.git("repack", "-ad")
	for _, args := range [][]string{
		git.Revision(head).VerifyTree(),
		git.Revision(head + "^1").VerifyCommit(),
		git.Revision(head + "^1").VerifyTree(),
		{"cat-file", "blob", head + ":trib.yaml"},
	} {
		want, err := f.repo.run(args...)
		before := gitRuns(f.repo.Dir)
		got, e := f.repo.git(args...)
		if err != nil || e != nil || got != want || gitRuns(f.repo.Dir) != before {
			t.Fatal(args, got, want, err, e)
		}
	}
}
