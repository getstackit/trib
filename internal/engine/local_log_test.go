package engine

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// utc writes UTC in one way. Git 2.43 says +00:00 where newer versions say Z, and trib
// reads both.
func utc(log string) string { return strings.ReplaceAll(log, "+00:00", "Z") }

func TestLocalLogMatchesGit(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	one := f.more("first")
	two := f.git("commit-tree", one+"^{tree}", "-p", one, "-m", "two\n\nTrib-Hotfix: abc")
	check := func(native bool, args ...string) {
		t.Helper()
		want, err := f.repo.run(args...)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := f.repo.localLog(args[1:])
		if ok != native || ok && utc(got) != utc(want) {
			t.Fatalf("%v: got %q (native %t), want %q", args, got, ok, want)
		}
	}
	work := func(native bool, parent, tip string) {
		t.Helper()
		check(native, "log", "--topo-order", "--boundary", workFormat, "^"+parent, tip)
	}
	work(true, base, two)
	work(true, one, one)
	check(true, "log", "--topo-order", "-z", mendFormat, "^"+base, two)
	check(true, "log", "-1", "--format=%B", two)
	work(true, two, one)
	for _, msg := range []string{"one\ntwo", "topic\n\nTrIb-StArT: topic", "work\n\nTrib-Agent: name\n session=1"} {
		work(false, base, f.git("commit-tree", base+"^{tree}", "-p", base, "-m", msg))
	}
	merge := f.git("commit-tree", base+"^{tree}", "-p", one, "-p", two, "-m", "merge")
	work(false, base, merge)
	history := func(native bool, skip, count, tip string) {
		t.Helper()
		check(native, "log", "--first-parent", "--skip="+skip, "--max-count="+count, "-z", historyFormat, tip)
	}
	history(true, "0", "60", one)
	history(true, "1", "1", two)
	history(true, "0", "1", merge)
	history(false, "0", "1", two)
}

func TestIncrementalPassHistory(t *testing.T) {
	f := newFixture(t)
	id := f.git("rev-parse", "HEAD")
	tip := ""
	for range shortWalk + 2 {
		var err error
		tip, err = f.repo.addPass(t.Context(), id, tip)
		if err != nil {
			t.Fatal(err)
		}
		args := []string{"log", "--first-parent", "--format=%s", tip}
		want, err := f.repo.run(args...)
		before := gitRuns(f.repo.Dir)
		if got, e := f.repo.git(args...); err != nil || e != nil || got != want || gitRuns(f.repo.Dir) != before {
			t.Fatal(got, want, err, e)
		}
	}
}

func TestSnapshotLandingsMatchGit(t *testing.T) {
	f := newFixture(t)
	root := f.git("rev-parse", "HEAD")
	makeCommit := func(parent, message string) string {
		return f.git("commit-tree", root+"^{tree}", "-p", parent, "-m", message)
	}
	check := func(tip string, n, calls int) {
		t.Helper()
		var q Queue
		before := gitRuns(f.repo.Dir)
		_, err := f.repo.historyWithQueue(tip, 0, n, &q)
		if got := gitRuns(f.repo.Dir) - before; err != nil || got != calls {
			t.Fatalf("%s: %d calls, want %d: %v", tip, got, calls, err)
		}
		want, err := f.repo.landings(tip, "", keepTimings)
		if err != nil || !reflect.DeepEqual(q.Landed, want) {
			t.Fatalf("got %+v, want %+v: %v", q.Landed, want, err)
		}
	}
	check(root, 60, 0)
	message := "Merge topic\n\nTitle\n\nTrib-Landed: topic request=" + root + " waited=2 together=3"
	tip := makeCommit(root, message)
	check(tip, 60, 0)
	check(makeCommit(tip, "next"), 1, 1)
	check(makeCommit(tip, message+"\nTrib-Landed: other request="+root), 60, 2)
	check(makeCommit(tip, "bad\n\nTrib-Landed: missing"), 60, 2)
	for range keepTimings - 1 {
		tip = makeCommit(tip, message)
	}
	check(tip, keepTimings, 1)
}

// Preserve Git's order for overlapping stacks, including timestamp ties.
func TestStackLogMatchesGit(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	create := func(parent, subject string, date int) string {
		t.Helper()
		env := []string{fmt.Sprintf("GIT_COMMITTER_DATE=@%d +0000", 1800000000+date)}
		id, err := f.repo.commands().RunEnv(t.Context(), env, "", "commit-tree", base+"^{tree}", "-p", parent, "-m", subject)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a := create(base, "a", 1)
	b := create(a, "b", 2)
	c := create(a, "c", 2)
	d := create(b, "d", 3)
	e := create(base, "e", 2)
	check := func(tips ...string) {
		t.Helper()
		args := append([]string{"log", "--topo-order", "--boundary", workFormat, "^" + base}, tips...)
		want, err := f.repo.run(args...)
		if err != nil {
			t.Fatal(err)
		}
		before := gitRuns(f.repo.Dir)
		got, err := f.repo.git(args...)
		if err != nil || utc(got) != utc(want) || gitRuns(f.repo.Dir) != before {
			t.Fatalf("tips %v: got %q, want %q (%v)", tips, got, want, err)
		}
		args[2], args[3] = "-z", mendFormat
		want, err = f.repo.run(args...)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := f.repo.localLog(args[1:]); !ok || got != want {
			t.Fatalf("hotfix tips %v: got %q, want %q", tips, got, want)
		}
	}
	for _, tips := range [][]string{{a, b}, {b, a}, {a, b, c}, {c, b, a}, {b, c, d, e}, {a, e, d, c}, {e, c, b, d}, {a, b, b}, {base, a}} {
		check(tips...)
	}
	// The target now has a and b, while c and d are still queued.
	root := base
	base = f.git("commit-tree", root+"^{tree}", "-p", root, "-p", b, "-m", "land b")
	check(a, b, root)
	check(a, b, c)
	check(d, b, a, d)
	check(e, b)
	check(base, a, e)
	next := create(base, "next", 5)
	base = create(base, "advanced", 6)
	check(next)
	check(next, next)
	// Distinct boundaries need Git's ordering. A merge that isn't on
	// the target must also stay on Git.
	for _, tips := range [][]string{{c, d}, {c, e}, {next, e}} {
		if _, ok := f.repo.stackLog(base, tips, true); ok {
			t.Fatal("expected fallback for different boundaries", tips)
		}
	}
	base = root
	other := create(base, "other", 4)
	merge := f.git("commit-tree", base+"^{tree}", "-p", b, "-p", other, "-m", "merge")
	marker := create(a, "work\n\nTrib-Start: branch", 2)
	for _, tips := range [][]string{{merge, b}, {a, marker}, {b, "missing"}} {
		if _, ok := f.repo.stackLog(base, tips, true); ok {
			t.Fatal("expected Git fallback", tips)
		}
	}
}

func BenchmarkStackLog(b *testing.B) {
	r, tree := selectionTree(b, "sha1")
	makeCommit := func(args ...string) string {
		id, err := r.run(append([]string{"commit-tree", tree}, args...)...)
		if err != nil {
			b.Fatal(err)
		}
		return id
	}
	base := makeCommit("-m", "base")
	parent := makeCommit("-p", base, "-m", "shared")
	args := []string{"log", "--topo-order", "--boundary", workFormat, "^" + base, parent}
	for i := range 5 {
		args = append(args, makeCommit("-p", parent, "-m", fmt.Sprint(i)))
	}
	other := makeCommit("-p", base, "-m", "other")
	advanced := makeCommit("-p", base, "-p", other, "-m", "land other")
	for _, target := range []string{base, advanced} {
		args[4] = "^" + target
		name := "direct"
		if target == advanced {
			name = "advanced"
		}
		for _, method := range []string{"git", "native"} {
			b.Run(name+"/"+method, func(b *testing.B) {
				for b.Loop() {
					if method == "git" {
						if _, err := r.run(args...); err != nil {
							b.Fatal(err)
						}
					} else if _, ok := r.localLog(args[1:]); !ok {
						b.Fatal("unexpected fallback")
					}
				}
			})
		}
	}
}
