package engine

import (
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
	check(true, "log", "-z", "--format=%H %P%n%B", "^"+base, two)
	check(true, "log", "-1", "--format=%B", two)
	work(false, two, one)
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
	check(tip, 60, 1)
	check(makeCommit(tip, "next"), 1, 1)
	check(makeCommit(tip, message+"\nTrib-Landed: other request="+root), 60, 2)
	check(makeCommit(tip, "bad\n\nTrib-Landed: missing"), 60, 2)
	for range keepTimings - 1 {
		tip = makeCommit(tip, message)
	}
	check(tip, keepTimings, 1)
}
