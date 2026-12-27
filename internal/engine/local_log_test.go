package engine

import "testing"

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
		if ok != native || ok && got != want {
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
