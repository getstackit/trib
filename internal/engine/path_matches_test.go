package engine

import (
	"io"
	"testing"
)

func TestSnapshotPathMatchesUseCurrentObjects(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r, tree := selectionTree(t, format)
		reader := newTrib(r, nil, io.Discard)
		matches := reader.snapshotReader().inputBatch().matches
		if matches == nil || reader.matches != nil || matches == reader.snapshotReader().matches {
			t.Fatal("match cache must belong to one snapshot")
		}
		change := func(mode, file, content string) string {
			t.Helper()
			blob, err := r.commands().Input(t.Context(), content, "hash-object", "-w", "--stdin")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = r.run("update-index", "--add", "--cacheinfo", mode, blob, file); err != nil {
				t.Fatal(err)
			}
			result, err := r.run("write-tree")
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
		paths := []string{"src/*/*", "!src/b"}
		check := func(tree string, always []string, calls int) string {
			t.Helper()
			before := gitRuns(r.Dir)
			got, why, err := r.only(tree, paths, always, fileSelection{preview: true, cache: subsetCache{}, matches: matches})
			if n := gitRuns(r.Dir) - before; err != nil || why != "" || n != calls {
				t.Fatalf("%s: %q, %v in %d calls, want %d", format, why, err, n, calls)
			}
			want, note, err := r.only(tree, paths, always, fileSelection{cache: subsetCache{}})
			if err != nil || note != "" || got != want {
				t.Fatalf("%s: got %s, Git gave %s %s %v", format, got, want, note, err)
			}
			return got
		}
		always := []string{"other"}
		first := check(tree, always, 4)
		tree = change("100755", "src/a/tool", "new")
		second := check(tree, always, 2)
		if second == first {
			t.Fatal("reused stale contents")
		}
		if got := check(change("100644", "src/drop", "ignored"), always, 2); got != second {
			t.Fatal("included unrelated change")
		}
		check(tree, []string{"src/drop"}, 4)
		check(change("100644", "src/a/tool", "new"), always, 4)
		check(change("100644", "src/a/more", "extra"), always, 4)
		matches = &pathMatches{bytes: maxPathMatchBytes}
		check(tree, always, 4)
		check(tree, always, 4)
	}
}
