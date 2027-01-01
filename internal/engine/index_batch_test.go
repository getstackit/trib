package engine

import (
	"testing"

	"github.com/getstackit/trib/internal/git"
)

func TestSnapshotBatchesOnlyMissingTrees(t *testing.T) {
	r, first := selectionTree(t, "sha1")
	run := func(args ...string) string {
		t.Helper()
		out, err := r.run(args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	run("update-index", "--cacheinfo", "100644", run("rev-parse", ":src/a/tool"), "src/a/tool")
	second := run("write-tree")
	q := &Queue{
		Branches: []Branch{{SHA: "a"}, {SHA: "alias"}},
		Requests: []Request{{SHA: "b"}},
		unlanded: &unlanded{commits: map[string]workCommit{"a": {tree: first}, "alias": {tree: first}, "b": {tree: second}}},
	}
	live := newReader(r, false)
	preview := live.inputBatch()
	preview.repo.view = &git.RefSnapshot{}
	preview.matches = &pathMatches{queue: q}
	defer preview.indexes.close()
	preview.trees[first], preview.trees[second] = first, second
	var check plannedCheck
	read := func(tree, pattern string, calls int) string {
		t.Helper()
		check.Files = []string{pattern}
		before := gitRuns(r.Dir)
		in, err := preview.input(check, tree)
		if n := gitRuns(r.Dir) - before; err != nil || !in.preview || n != calls {
			t.Fatalf("%s %s: %+v in %d calls, want %d (%v)", tree, pattern, in, n, calls, err)
		}
		want, why, err := r.selectFiles(tree, check.Files, nil, false, fileSelection{cache: subsetCache{}})
		if err != nil || why != "" || in.tree != want {
			t.Fatalf("preview %s, Git gave %s %q (%v)", in.tree, want, why, err)
		}
		return in.tree
	}
	a := read(first, "src/a/*", 1)
	b := read(second, "src/a/*", 0)
	if a == b || len(preview.matches.staged) != 2 || preview.indexes[first].dir != "" || preview.indexes[second].dir != "" {
		t.Fatal("expected distinct trees without temporary indexes")
	}
	// A pathspec requiring Git should initialize the index just once.
	read(first, "src/?/tool", 2)
	read(first, "src/?/link", 1)

	// A fresh snapshot with a single uncached tree cannot benefit from a batch.
	m := pathMatches{queue: q}
	paths := []string{"src/a/*"}
	known := map[string]input{string(appendSelectionKey(nil, first, paths, nil)): {}}
	before := gitRuns(r.Dir)
	m.prepare(r, second, paths, nil, known)
	if gitRuns(r.Dir) != before || len(m.staged) != 0 {
		t.Fatal("prefetched a tree with a known selection")
	}
}
