package engine

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestExtentLogBatchesMisses(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	f.write("old", "one\ntwo\nthree\n")
	f.git("commit", "-qm", "add\n\n"+trailer("build", evidenceKey("test", "command"), time.Second, ""))
	add := f.git("rev-parse", "HEAD")
	f.git("mv", "old", "new")
	f.write("new", "one\ntwo\nthree\nfour\n")
	f.git("commit", "-qm", "rename")
	rename := f.git("rev-parse", "HEAD")
	f.write("binary", "\x00\x01data")
	f.git("commit", "-qm", "binary")
	binary := f.git("rev-parse", "HEAD")
	f.git("switch", "-qc", "side", base)
	f.write("side", "side\n")
	f.git("commit", "-qm", "side")
	side := f.git("rev-parse", "HEAD")
	merge := f.git("commit-tree", binary+"^{tree}", "-p", binary, "-p", side, "-m", "merge")
	records := func(out string) []string {
		entries := strings.Split(strings.TrimPrefix(out, "\x01"), "\x01")
		slices.Sort(entries)
		return entries
	}
	check := func(calls int, tips ...string) {
		t.Helper()
		work, err := f.repo.work(base, tips...)
		if err != nil {
			t.Fatal(err)
		}
		want, err := f.repo.run(append([]string{"log", "-z", "--numstat", extentFormat, "^" + base}, tips...)...)
		if err != nil {
			t.Fatal(err)
		}
		before := gitRuns(f.repo.Dir)
		got, err := f.repo.extentLog(base, &unlanded{work: work})
		if n := gitRuns(f.repo.Dir) - before; err != nil || calls != n || !slices.Equal(records(got), records(want)) {
			t.Fatalf("got %q in %d calls, want %q in %d (%v)", got, n, want, calls, err)
		}
	}
	check(1, rename)
	check(0, add)
	check(1, binary, side)
	check(0, side, rename)
	check(1, merge)
	check(0, binary)
	f.git("config", "diff.renames", "false")
	check(1, rename)
}

func BenchmarkExtentQueue(b *testing.B) {
	r, tree := selectionTree(b, "sha1")
	empty, err := r.run("mktree")
	if err != nil {
		b.Fatal(err)
	}
	root, err := r.run("commit-tree", empty, "-m", "base")
	if err != nil {
		b.Fatal(err)
	}
	var tips []string
	for i := range 16 {
		id, err := r.run("commit-tree", tree, "-p", root, "-m", fmt.Sprintf("change %d\n\nTrib-Evidence: test", i))
		if err != nil {
			b.Fatal(err)
		}
		tips = append(tips, id)
	}
	for _, method := range []string{"range", "commits"} {
		b.Run(method, func(b *testing.B) {
			repositories.Delete(r.Dir)
			before := gitRuns(r.Dir)
			for n := 1; b.Loop(); n = n%65535 + 1 {
				var selected []string
				var queue unlanded
				for i, id := range tips {
					if n&(1<<i) != 0 {
						selected = append(selected, id)
						queue.work = append(queue.work, workCommit{sha: id})
					}
				}
				var err error
				if method == "range" {
					_, err = r.log(root, selected, "-z", "--numstat", extentFormat)
				} else {
					_, err = r.extentLog(root, &queue)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(gitRuns(r.Dir)-before)/float64(b.N), "git/op")
		})
	}
}

func TestEmptyStatsMatchGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r, tree := selectionTree(t, format)
		run := func(args ...string) string {
			t.Helper()
			out, err := r.run(args...)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		root := run("commit-tree", tree, "-m", "base")
		blob := run("hash-object", "-w", "--stdin")
		for _, name := range []string{"aaa", "zzz", "line\nbreak", "tab\tstop"} {
			run("update-index", "--add", "--cacheinfo", "100644", blob, name)
		}
		next := run("write-tree")
		one := run("commit-tree", next, "-p", root, "-m", "add empty files")
		two := run("commit-tree", next, "-p", one, "-m", "unchanged")
		want := run("log", "--no-walk=unsorted", "-z", "--numstat", extentFormat, two, one)
		before := gitRuns(r.Dir)
		got, err := r.extentLog(root, &unlanded{work: []workCommit{{sha: two}, {sha: one}}})
		if err != nil || got != want || gitRuns(r.Dir) != before {
			t.Fatalf("%s: got %q want %q: %v", format, got, want, err)
		}
		for _, id := range []string{
			run("commit-tree", tree, "-p", one, "-m", "delete"),
			run("commit-tree", next, "-p", one, "-m", "test\n\ntRiB-EvIdEnCe: test"),
			run("commit-tree", next, "-p", two, "-p", one, "-m", "merge"),
		} {
			if _, ok := r.emptyStats([]string{one, id}); ok {
				t.Fatal("expected Git fallback", id)
			}
		}
	}
}
