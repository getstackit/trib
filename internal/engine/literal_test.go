package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/getstackit/trib/internal/git"
)

func TestLiteralInputsMatchGit(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{".gitignore", "src/.gitattributes", "src/lib/.gitignore", "src/lib/main.go", "src/lib/tab\tand\nnewline", "src/library/unrelated", "src/test", "other"} {
		f.write(name, "")
	}
	f.git("commit", "-qm", "files")
	tree := f.git("rev-parse", "HEAD^{tree}")
	for _, paths := range [][]string{{"src/lib"}, {"src/lib/main.go", "other"}, {"src", "other"}, {"missing"}, {"src/lib", "absent"}, {"src/lib/tab\tand\nnewline"}, {"src/lib", "src/lib/main.go"}} {
		want, why, err := f.repo.selectFiles(tree, paths, nil, false, fileSelection{cache: subsetCache{}})
		if err != nil {
			t.Fatal(err)
		}
		got, note, err := f.repo.only(tree, paths, nil, fileSelection{cache: subsetCache{}})
		if err != nil || got != want || note != why {
			t.Errorf("%q: got %s %q %v, want %s %q", paths, got, note, err, want, why)
		}
	}
}

func TestBatchedInputsMatchSeparateIndexes(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"api/.gitignore", "api/x", "web/y", "mise.toml", "nested/mise.toml"} {
		f.write(name, "")
	}
	tree := f.git("write-tree")
	indexes := fileIndexes{}
	defer indexes.close()
	for _, test := range []struct{ paths, always []string }{
		{[]string{"api/*"}, []string{"**/mise.toml"}},
		{[]string{"web"}, []string{"**/mise.toml"}},
		{[]string{"web"}, []string{"mise.toml"}},
		{[]string{"!web"}, nil},
		{[]string{"missing/*"}, nil},
		{[]string{"web"}, nil},
	} {
		want, why, err := f.repo.only(tree, test.paths, test.always, fileSelection{cache: subsetCache{}})
		if err != nil {
			t.Fatal(err)
		}
		got, note, err := f.repo.only(tree, test.paths, test.always, fileSelection{cache: subsetCache{}, indexes: indexes})
		if err != nil || got != want || note != why {
			t.Errorf("%v: got %q %q %v, want %q %q", test, got, note, err, want, why)
		}
	}
}

func selectionTree(t testing.TB, format string) (Repo, string) {
	t.Helper()
	r := Repo{Dir: t.TempDir()}
	run := func(data string, args ...string) string {
		t.Helper()
		out, err := r.commands().Input(t.Context(), data, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	run("", "init", "-q", "--object-format="+format)
	blob := run("data", "hash-object", "-w", "--stdin")
	run("100755 "+blob+"\tsrc/a/tool\n120000 "+blob+"\tsrc/b/link\n100644 "+blob+"\tsrc/drop\n100644 "+blob+"\tsrc/.gitignore\n100644 "+blob+"\tother\n", "update-index", "--index-info")
	return r, run("", "write-tree")
}

func TestNativeSelectionMatchesGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r, tree := selectionTree(t, format)
		paths := []string{"src/a", "src/b/link"}
		before := gitRuns(r.Dir)
		got, ok, err := r.nativeSubset(tree, paths, subsetCache{})
		if !ok || err != nil || gitRuns(r.Dir)-before != 1 {
			t.Fatalf("%s: expected a single pack, got %q, %v, %v", format, got, ok, err)
		}
		if _, err := r.run("fsck", "--strict", got); err != nil {
			t.Fatal(err)
		}
		want, why, err := r.selectFiles(tree, paths, nil, false, fileSelection{cache: subsetCache{}})
		if err != nil || why != "" || got != want {
			t.Fatalf("%s: got %s, want %s (%s, %v)", format, got, want, why, err)
		}
		if _, err := r.run("update-ref", "refs/tags/source", tree); err != nil {
			t.Fatal(err)
		}
		if _, err := r.run("repack", "-ad"); err != nil {
			t.Fatal(err)
		}
		if _, _, loose := r.object(tree); loose {
			t.Fatal("test tree still loose")
		}
		if got, ok, err := r.nativeSubset(tree, paths, subsetCache{}); err != nil || !ok || got != want {
			t.Fatal(format, got, ok, err)
		}
	}
}

func TestRecursiveInputsMatchGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r, tree := selectionTree(t, format)
		for _, tc := range []struct {
			paths  []string
			native bool
		}{
			{[]string{"src/**"}, true},
			{[]string{"src/**", "!src/b"}, true},
			{[]string{"src/**", "!src/b/link", "!src/.gitignore"}, true},
			{[]string{"src/a/**", "src/b/**"}, true},
			{[]string{"src/**", "!src/d"}, true},
			{[]string{"src/**", "!src"}, false},
			{[]string{"src/**", "other/**"}, false},
			{[]string{"src/**", "!src/*"}, false},
			{[]string{"missing/**"}, false},
			{[]string{"other/**"}, false},
		} {
			paths := tc.paths
			want, why, err := r.selectFiles(tree, paths, nil, false, fileSelection{cache: subsetCache{}})
			if err != nil {
				t.Fatal(err)
			}
			before := gitRuns(r.Dir)
			got, note, err := r.only(tree, paths, nil, fileSelection{cache: subsetCache{}})
			if err != nil || got != want || why != note {
				t.Fatalf("%s %q: got %s %q %v, want %s %q", format, paths, got, note, err, want, why)
			}
			if tc.native && gitRuns(r.Dir)-before > 1 {
				t.Fatalf("%q: expected at most one pack", paths)
			}
		}
	}
}

func BenchmarkCheckSelection(b *testing.B) {
	r, tree := selectionTree(b, "sha1")
	b.Run("loose", func(b *testing.B) { benchmarkSelection(b, r, tree) })
	if _, err := r.run("update-ref", "refs/tags/source", tree); err != nil {
		b.Fatal(err)
	}
	if _, err := r.run("repack", "-ad"); err != nil {
		b.Fatal(err)
	}
	b.Run("packed", func(b *testing.B) { benchmarkSelection(b, r, tree) })
}

func benchmarkSelection(b *testing.B, r Repo, tree string) {
	b.Run("literal", func(b *testing.B) { benchmarkPaths(b, r, tree, []string{"src/a", "src/b/link"}, true) })
	b.Run("recursive", func(b *testing.B) { benchmarkPaths(b, r, tree, []string{"src/**", "!src/b"}, false) })
}

func benchmarkPaths(b *testing.B, r Repo, tree string, paths []string, literal bool) {
	want, _, err := r.selectFiles(tree, paths, nil, literal, fileSelection{cache: subsetCache{}})
	if err != nil {
		b.Fatal(err)
	}
	for _, method := range []string{"index", "pack"} {
		b.Run(method, func(b *testing.B) {
			before := gitRuns(r.Dir)
			for b.Loop() {
				var got string
				var err error
				if method == "index" {
					got, _, err = r.selectFiles(tree, paths, nil, literal, fileSelection{cache: subsetCache{}})
				} else {
					got, _, err = r.only(tree, paths, nil, fileSelection{cache: subsetCache{}})
				}
				if err != nil || got != want {
					b.Fatal(got, err)
				}
			}
			b.ReportMetric(float64(gitRuns(r.Dir)-before)/float64(b.N), "git/op")
		})
	}
}

func TestPlanSharesSourceIndexAndMiseFiles(t *testing.T) {
	f := newFixture(t)
	f.withParts(`checks:
  web: {mise: web, files: ["web/*"]}
  api: {mise: api, files: ["api/*"]}
stages: [{name: fast, checks: [web, api]}]
`)
	f.write("mise.toml", "")
	tree := f.git("write-tree")
	cfg, err := f.repo.config(tree)
	if err != nil {
		t.Fatal(err)
	}
	before := gitRuns(f.repo.Dir)
	checks, err := f.planChecks(cfg, cfg.Stages[0], tree, nil)
	if err != nil {
		t.Fatal(err)
	}
	// One read-tree, listing and tool search. Each selection matches
	// paths, fills its own index and writes a tree.
	if n := gitRuns(f.repo.Dir) - before; n != 3+3*len(checks) {
		t.Fatalf("planned %d checks with %d Git calls", len(checks), n)
	}
	for _, c := range checks {
		want, why, err := f.repo.only(tree, c.Files, c.Always(), fileSelection{cache: subsetCache{}})
		if err != nil || why != "" || c.key != (input{tree: want}).key(c) {
			t.Fatal(c.name, want, why, err)
		}
	}
}

func TestSnapshotInputBeforeCheckoutOrDiff(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		for _, checkout := range []bool{true, false} {
			r, tree := selectionTree(t, format)
			live := newReader(r, false)
			preview := live.inputBatch()
			preview.repo.view = &git.RefSnapshot{}
			c := plannedCheck{Files: []string{"src/*/*"}}
			in, err := preview.input(c, tree)
			preview.indexes.close()
			if err != nil || !in.only || !in.preview {
				t.Fatalf("%s: %+v, %v", format, in, err)
			}
			if _, err := r.run("cat-file", "-e", in.tree); err == nil {
				t.Fatal("snapshot wrote a tree")
			}
			// The live reader shares the selection cache. Both checkout and
			// impact analysis must get an object that Git can actually read.
			real, err := live.filesFor(c, tree, checkout)
			if err != nil || real.preview || real.tree != in.tree {
				t.Fatalf("%s: preview %q, live %+v (%v)", format, in.tree, real, err)
			}
			ref := real.tree
			if checkout {
				ref = real.commit
				dir := filepath.Join(t.TempDir(), "work")
				remove, err := newLocal(r, 1).checkout(t.Context(), dir, ref)
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(filepath.Join(dir, "src", "a", "tool"))
				remove()
				if err != nil || string(data) != "data" {
					t.Fatalf("%s: checked out %q (%v)", format, data, err)
				}
			}
			files, err := r.run("ls-tree", "-r", "--name-only", ref)
			if err != nil || files != "src/.gitignore\nsrc/a/tool\nsrc/b/link" {
				t.Fatalf("%s: %q (%v)", format, files, err)
			}
		}
	}
}
