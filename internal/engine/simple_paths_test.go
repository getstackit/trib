package engine

import (
	"strings"
	"testing"
)

func TestSnapshotSimpleMatchesAgreeWithGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r, _ := selectionTree(t, format)
		blob, err := r.run("rev-parse", ":other")
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"top.go", "lib.go/code", ".hidden.go", "src/.gitattributes", "src/main.go", "src/a/a_test.go", "src/b/b.go", "src/b/tab\tand\nnewline.go", "src2/other.go", "src/a/.gitignore", "tools/mise.toml"} {
			if _, err := r.run("update-index", "--add", "--cacheinfo", "100644", blob, name); err != nil {
				t.Fatal(err)
			}
		}
		tree, err := r.run("write-tree")
		if err != nil {
			t.Fatal(err)
		}
		all, err := r.run("ls-files", "-z", "--stage")
		if err != nil {
			t.Fatal(err)
		}
		index := fileIndex{all: strings.Split(strings.TrimSuffix(all, "\x00"), "\x00"), matches: map[string][]bool{}}
		for _, paths := range [][]string{
			{"*"}, {"*.go"}, {"**/*.go"}, {"src/*"}, {"src/**/*.go"}, {"src/a/*_test.go"},
			{"src/a", "src/b/link"}, {"!*.go", "!src/a"}, {"src", "!src/**/*_test.go"},
			{"!src/b", "**/*.go"}, {"src/a/tool", "**/*.go", "src"}, {"!missing"}, {"src/b/tab\tand\nnewline.go"},
		} {
			got, unchecked := index.simpleMatches(paths)
			want, err := r.run(append([]string{"ls-files", "-z", "--error-unmatch", "--"}, pathspecs(paths)...)...)
			if len(unchecked) != 0 || err != nil || got != want {
				t.Errorf("%s %q: got %q (unchecked %q), Git gave %q (%v)", format, paths, got, unchecked, want, err)
			}
		}
		for _, tc := range []struct {
			paths, always []string
			calls         int
		}{
			{[]string{"src/**/*.go", "!src/b"}, nil, 2},
			{[]string{"src/a", "src/b/link"}, []string{"**/mise.toml"}, 3},
			{[]string{"!src/a"}, nil, 2},
			{[]string{"src/?/*.go"}, nil, 3},
			{[]string{"src/*.go", "!src"}, nil, 3},
			{[]string{"src/*.go", "missing"}, nil, 4},
			{[]string{"src", "src/a/tool", "**/*.go", "missing", "also-missing"}, nil, 4},
			{[]string{"src/a", "!src/a", "src/?/tool", "missing"}, nil, 6},
		} {
			before := gitRuns(r.Dir)
			got, note, err := r.only(tree, tc.paths, tc.always, fileSelection{preview: true, matches: &pathMatches{}, cache: subsetCache{}})
			if n := gitRuns(r.Dir) - before; err != nil || n != tc.calls {
				t.Fatalf("%s %q: %d Git calls, want %d (%v)", format, tc.paths, n, tc.calls, err)
			}
			want, why, err := r.only(tree, tc.paths, tc.always, fileSelection{cache: subsetCache{}})
			if err != nil || got != want || note != why {
				t.Fatalf("%s %q: got %q %q, Git gave %q %q (%v)", format, tc.paths, got, note, want, why, err)
			}
		}
	}
}

func TestSnapshotSimpleMatchesFallback(t *testing.T) {
	index := fileIndex{matches: map[string][]bool{}, all: []string{"100644 id 0\tfile.go", "100644 id 0\tsrc/a.go"}}
	for _, p := range []string{"", "!", "!a\x00b", "file.go/", "src/../file.go", "src/**", "src**/*.go", "**/**/a.go", "src/*/*.go", "f*.go", "file.?o", "[a-z]*", ":file.go", "file\\.go"} {
		if got, _ := index.simpleMatches([]string{"file.go", p}); got != "" {
			t.Errorf("accepted %q", p)
		}
	}
	paths := []string{"*.go"}
	index.all = append(index.all, "160000 id 0\tmodule")
	if got, _ := index.simpleMatches(paths); got != "" {
		t.Error("accepted submodule")
	}
	for _, name := range []string{".gitignore/child", "src/.gitattributes/child"} {
		index.all[2] = "100644 id 0\t" + name
		if got, _ := index.simpleMatches([]string{"src"}); got != "" {
			t.Errorf("accepted metadata directory %q", name)
		}
	}
	index.all = index.all[:2]
	t.Setenv("GIT_ICASE_PATHSPECS", "1")
	if got, _ := index.simpleMatches(paths); got != "" {
		t.Error("ignored pathspec override")
	}
}

func TestSnapshotLiteralsShareGlobListing(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r, tree := selectionTree(t, format)
		selection := fileSelection{preview: true, matches: &pathMatches{}, cache: subsetCache{}, indexes: fileIndexes{}}
		defer selection.indexes.close()
		if _, why, err := r.only(tree, []string{"src/*/*"}, nil, selection); err != nil || why != "" {
			t.Fatal(why, err)
		}
		for _, paths := range [][]string{{"src/a"}, {"src/a/tool", "other"}, {"src/b/link"}, {"src", "src/drop"}} {
			before := gitRuns(r.Dir)
			got, note, err := r.only(tree, paths, nil, selection)
			if err != nil || note != "" || gitRuns(r.Dir) != before {
				t.Fatalf("%s %q: expected an in-memory preview, got %s %q (%v)", format, paths, got, note, err)
			}
			want, why, err := r.selectFiles(tree, paths, nil, true, fileSelection{cache: subsetCache{}})
			if err != nil || got != want || why != "" {
				t.Fatalf("%s %q: preview %s, Git gave %s %q (%v)", format, paths, got, want, why, err)
			}
		}
		if _, note, err := r.only(tree, []string{"src/a", "missing"}, nil, selection); err != nil || note != `nothing matches "missing"` {
			t.Fatal(note, err)
		}
	}
}
