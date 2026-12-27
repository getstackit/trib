package engine

import (
	"fmt"
	"strings"
	"testing"
)

func TestRecentObjectsMatchGit(t *testing.T) {
	f := newFixture(t)
	r := f.repo
	tree := f.git("rev-parse", "HEAD^{tree}")
	commit := func(n int, parents ...string) string {
		t.Helper()
		args := []string{"commit-tree", tree}
		for _, p := range parents {
			args = append(args, "-p", p)
		}
		date := fmt.Sprintf("@%d +0530", 1700000000+n%3)
		body := fmt.Sprintf("change %d\n\nTrib-Evidence: check passed key=abc run=1s\n", n)
		id, err := r.commands().RunEnv(t.Context(), []string{"GIT_COMMITTER_DATE=" + date}, body, args...)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	root := commit(0)
	left, right := commit(1, root), commit(4, root)
	// Equal dates on opposing sides, disordered dates and shared parents.
	a, b := commit(2, left, right), commit(3, right, left)
	merge := commit(5, a, b)
	tip := commit(6, merge)
	for _, id := range []string{merge, tip, a, b, root} {
		want, err := r.run(recent(id)...)
		if err != nil {
			t.Fatal(err)
		}
		before := gitRuns(r.Dir)
		got, err := r.git(recent(id)...)
		if err != nil || got != want || gitRuns(r.Dir) != before {
			t.Fatalf("%s: got %q, want %q (%v)", id, got, want, err)
		}
	}
	f.git("replace", tip, left)
	want, err := r.run(recent(tip)...)
	if got, e := r.git(recent(tip)...); e != nil || err != nil || got != want {
		t.Fatal("ignored replacement", err, e)
	}
}

func TestRecentExtendsPackedParent(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	f.git("repack", "-ad")
	if _, ok := f.repo.recentObjects(base); ok {
		t.Fatal("read a packed history directly")
	}
	if _, err := f.repo.past(base); err != nil {
		t.Fatal(err)
	}
	child := f.more("child")
	want, err := f.repo.run(recent(child)...)
	before := gitRuns(f.repo.Dir)
	if got, e := f.repo.git(recent(child)...); err != nil || e != nil || utc(got) != utc(want) || gitRuns(f.repo.Dir) != before {
		t.Fatal(got, want, e, err)
	}
	log := strings.Repeat("message\n\x00\n", mostPast)
	if got := historyPrefix(log, mostPast-1); got != strings.TrimSuffix(log, "\nmessage\n\x00\n") {
		t.Fatal("extended history exceeds the limit")
	}
}

func BenchmarkRecentObjects(b *testing.B) {
	r, tree := selectionTree(b, "sha1")
	var id string
	for range 8 {
		args := []string{"-c", "commit.gpgSign=false", "commit-tree", tree, "-m", "evidence"}
		if id != "" {
			args = append(args, "-p", id)
		}
		var err error
		id, err = r.run(args...)
		if err != nil {
			b.Fatal(err)
		}
	}
	args := recent(id)
	want, err := r.run(args...)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("git", func(b *testing.B) {
		for b.Loop() {
			if got, err := r.run(args...); err != nil || got != want {
				b.Fatal(err)
			}
		}
	})
	b.Run("loose", func(b *testing.B) {
		for b.Loop() {
			if got, ok := r.recentObjects(id); !ok || got != want {
				b.Fatal("different history")
			}
		}
	})
}
