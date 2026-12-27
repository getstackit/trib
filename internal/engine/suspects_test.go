package engine

import (
	"fmt"
	"maps"
	"testing"
)

func TestSettingsIDsMatchGit(t *testing.T) {
	f := newFixture(t)
	first := f.git("rev-parse", "HEAD^{tree}")
	f.write("trib.yaml", "new settings")
	second := f.git("write-tree")
	f.git("commit", "-qm", "settings")
	f.git("rm", "-q", "trib.yaml")
	empty := f.git("write-tree")
	f.git("commit", "-qm", "remove")
	check := func(calls int, trees ...string) {
		t.Helper()
		want := map[string]string{}
		for _, tree := range trees {
			want[tree], _ = f.repo.run("rev-parse", "--verify", "--quiet", tree+":trib.yaml")
		}
		before := gitRuns(f.repo.Dir)
		got := f.repo.settingsIDs(trees)
		if n := gitRuns(f.repo.Dir) - before; n != calls || !maps.Equal(got, want) {
			t.Fatalf("%v in %d calls, want %v in %d", got, n, want, calls)
		}
	}
	check(0, first, second, first)
	check(1, first, empty, second, empty)
	f.git("repack", "-ad")
	check(0, first, second)
	for _, name := range []string{first, "HEAD^", "main~1"} {
		args := []string{"rev-parse", "--verify", name + ":trib.yaml"}
		want, err := f.repo.run(args...)
		got, e := f.repo.git(args...)
		if err != nil || e != nil || got != want {
			t.Fatalf("%s: %s, %v, want %s, %v", name, got, e, want, err)
		}
	}
	f.git("replace", first, second)
	check(1, first, second, empty)
}

func BenchmarkSettingsIDs(b *testing.B) {
	r, _ := selectionTree(b, "sha1")
	run := func(args ...string) string {
		b.Helper()
		out, err := r.run(args...)
		if err != nil {
			b.Fatal(err)
		}
		return out
	}
	want := make(map[string]string)
	var trees []string
	for i := range 16 {
		id, err := r.commands().Input(b.Context(), fmt.Sprint(i), "hash-object", "-w", "--stdin")
		if err != nil {
			b.Fatal(err)
		}
		run("update-index", "--add", "--cacheinfo", "100644,"+id+",trib.yaml")
		tree := run("write-tree")
		want[tree] = id
		trees = append(trees, tree)
		run("commit", "-qm", "change")
	}
	for _, layout := range []string{"loose", "packed"} {
		if layout == "packed" {
			run("repack", "-ad")
		}
		b.Run(layout+"/separate", func(b *testing.B) {
			for b.Loop() {
				for _, tree := range trees {
					if run("rev-parse", "--verify", "--quiet", tree+":trib.yaml") != want[tree] {
						b.Fatal("wrong tree")
					}
				}
			}
		})
		b.Run(layout+"/batch", func(b *testing.B) {
			got := make(map[string]string)
			for b.Loop() {
				r.readSettingsIDs(trees, got)
				if !maps.Equal(got, want) {
					b.Fatal("wrong batch")
				}
			}
		})
		b.Run(layout+"/native", func(b *testing.B) {
			for b.Loop() {
				if got := r.settingsIDs(trees); !maps.Equal(got, want) {
					b.Fatal("wrong native answer")
				}
			}
		})
	}
}
