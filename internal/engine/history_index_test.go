package engine

import (
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"
)

func TestHistoryIndexSharesOnlyUnchangedRecords(t *testing.T) {
	var h historyIndex
	const a = "a\ntree\nparent\n2026-01-01T00:00:00Z\nc@example.com\nsubject\nTrib-Evidence: test passed key=k run=2s failed=1\x00"
	const b = "b\nother\na\n2026-01-02T00:00:00Z\nc@example.com\nnext\x00"
	old := h.parse(a)
	next := h.parse(b + "\n" + a)
	if len(next) != 2 || next[0].sha != "b" || next[1] != old[0] {
		t.Fatal("overlapping history was not reused in Git order")
	}
	if proofs := next[1].proofs; len(proofs) != 1 || proofs[0].run != 2*time.Second || proofs[0].failed != 1 {
		t.Fatalf("proofs: %+v", proofs)
	}
	rewritten := h.parse(strings.Replace(a, "parent", "", 1))
	if len(rewritten) != 1 || len(rewritten[0].parents) != 0 || old[0].parents[0] != "parent" {
		t.Fatal("changed history reused stale parents")
	}
	h.bytes = historyBytes
	h.parse(b + "new\nt\n\nd\nc\nm")
	if len(h.entries) != 1 || h.parse(a)[0] == old[0] {
		t.Fatal("index did not evict old records")
	}
}

func benchmarkHistoryLog(n int) string {
	var log strings.Builder
	for i := range n {
		fmt.Fprintf(&log, "%040x\ntree\nparent\n2026-01-01T00:00:00Z\nc@example.com\nsubject\nTrib-Evidence: test passed key=%d run=2s\x00\n", i, i)
	}
	return log.String()
}

func BenchmarkHistoryIndex(b *testing.B) {
	log := benchmarkHistoryLog(mostPast)
	for _, warm := range []bool{false, true} {
		b.Run(fmt.Sprintf("warm=%t", warm), func(b *testing.B) {
			var h historyIndex
			h.parse(log)
			b.ReportAllocs()
			for b.Loop() {
				if !warm {
					h.entries = nil
				}
				h.parse(log)
			}
		})
	}
}

func TestSnapshotHistoryUsesEachStagesTarget(t *testing.T) {
	f := newFixture(t)
	f.write("trib.yaml", "checks: {a: echo a, b: echo b}\nstages: [{name: fast, checks: [a]}, {name: soak, checks: [b]}]\n")
	f.git("commit", "-qm", "two stages")
	base := f.git("rev-parse", "HEAD")
	f.git("tag", "confidence/fast", base)
	f.git("commit", "--allow-empty", "-qm", "passed", "-m", "Trib-Evidence: b passed key=k run=2s failed=1")
	head := f.git("rev-parse", "HEAD")
	read := func() []StageSnapshot {
		t.Helper()
		s, err := f.snapshot("main", "main", false)
		if err != nil {
			t.Fatal(err)
		}
		if f.repo.snapshotPast != nil {
			t.Fatal("snapshot history leaked into the live reader")
		}
		return s.Stages
	}
	stages := read()
	// Flakes are about the branch, timings are about the stage target.
	if stages[0].Behind != 1 || len(stages[0].Flaky) != 0 || stages[1].Target != base || len(stages[1].Timings) != 0 || len(stages[1].Flaky) != 1 {
		t.Fatalf("staggered stages: %+v", stages)
	}
	f.git("tag", "-f", "confidence/fast", head)
	stages = read()
	if stages[0].Behind != 0 || stages[1].Target != head || len(stages[1].Timings) != 1 || stages[1].Timings[0].Commit != head {
		t.Fatalf("aligned stages: %+v", stages)
	}
	f.git("replace", head, base)
	stages = read()
	if len(stages[1].Timings) != 0 || len(stages[1].Flaky) != 0 {
		t.Fatal("reused history after a replacement changed it")
	}
}

func TestFirstParentStepsStopAtHistoryBoundary(t *testing.T) {
	past := []*pastCommit{
		{sha: "merge", parents: []string{"main", "side"}},
		{sha: "side"},
		{sha: "main", parents: []string{"base"}},
	}
	if got := maps.Collect(firstParentSteps("merge", past)); !maps.Equal(got, map[string]int{"main": 1, "base": 2}) {
		t.Fatal(got)
	}
	past = append(past, &pastCommit{sha: "base"})
	if got := maps.Collect(firstParentSteps("merge", past)); got[""] != 3 {
		t.Fatal(got)
	}
}

func TestFirstParentStepsOutOfOrder(t *testing.T) {
	// A side branch can make Git visit a first parent before its child.
	past := []*pastCommit{
		{sha: "merge", parents: []string{"main", "side"}},
		{sha: "side", parents: []string{"base"}},
		{sha: "base", parents: []string{"root"}},
		{sha: "main", parents: []string{"base"}},
		{sha: "root"},
	}
	want := map[string]int{"main": 1, "base": 2, "root": 3, "": 4}
	if got := maps.Collect(firstParentSteps("merge", past)); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for parent, n := range firstParentSteps("merge", past) {
		if parent != "main" || n != 1 {
			t.Fatalf("first step %s at %d", parent, n)
		}
		break
	}
}

func TestSnapshotEvidenceNeedsSameTrustedHistory(t *testing.T) {
	var h historyIndex
	const a = "a\ntree\nparent\n2026-01-01T00:00:00Z\na@example.com\nfirst\nTrib-Evidence: test passed key=k run=1s\x00"
	const b = "b\nnext\na\n2026-01-02T00:00:00Z\nb@example.com\nnext\nTrib-Evidence: test passed key=k run=2s\x00"
	full := h.parse(b + a)
	_, first := h.forSnapshot(full, true)
	// The same head may lose a trusted commit. Another stage can also
	// have a different newest pass for the same inputs.
	onlyA, _ := h.forSnapshot(full[1:], true)
	if onlyA["k"][0].commit != "a" {
		t.Fatal(onlyA)
	}
	got, again := h.forSnapshot(h.parse(b+a), true)
	if got["k"][0].commit != "b" || &first[0] != &again[0] {
		t.Fatal("identical walk was not reused")
	}
	reordered, _ := h.forSnapshot(h.parse(a+b), true)
	if reordered["k"][0].commit != "a" {
		t.Fatal("ignored history order")
	}
	changed, _ := h.forSnapshot(h.parse(strings.Replace(b, "key=k", "key=new", 1)+a), true)
	if changed["k"][0].commit != "a" || changed["new"][0].commit != "b" {
		t.Fatal("ignored changed proof")
	}
	h.bytes = historyBytes
	h.parse("new\nnext\nb\n2026-01-03T00:00:00Z\nx@example.com\nmessage\x00")
	h.forSnapshot(full, true)
	for _, saved := range h.recent {
		if saved != nil {
			t.Fatal("retained evidence after record eviction")
		}
	}
}

func TestSnapshotEvidenceDependsOnWhoMerged(t *testing.T) {
	var h historyIndex
	const merge = "m\ntree\nbase side\n2026-01-02T00:00:00Z\ntrib@localhost\nmerge\x00"
	const side = "side\ntree\nbase\n2026-01-01T00:00:00Z\na@example.com\nwork\nTrib-Evidence: test passed key=k run=1s\x00"
	manual := h.parse(strings.Replace(merge, tribAddress, "other@example.com", 1) + side)
	landed := h.parse(merge + side)
	for _, step := range []struct {
		past   []*pastCommit
		anyone bool
		want   int
	}{
		{manual, true, 1},
		{manual, false, 0},
		{landed, false, 1},
		{manual, false, 0},
		{manual, true, 1},
	} {
		found, timings := h.forSnapshot(step.past, step.anyone)
		if len(found["k"]) != step.want || len(timings) != step.want {
			t.Fatalf("merged by %s, anyone=%t: got %v and %v", step.past[0].committer, step.anyone, found, timings)
		}
	}
}

// Each refresh visits the same targets in order. A cache smaller than
// the number of targets can miss on every stage of every refresh.
func BenchmarkStaggeredEvidence(b *testing.B) {
	var h historyIndex
	past := h.parse(benchmarkHistoryLog(mostPast + 3))
	b.ReportAllocs()
	for b.Loop() {
		for i := range 4 {
			found, _ := h.forSnapshot(past[i:i+mostPast], true)
			if len(found) != mostPast {
				b.Fatal("missing evidence")
			}
		}
	}
}

func TestSnapshotTimingsArePrivate(t *testing.T) {
	f := newFixture(t)
	f.git("commit", "--allow-empty", "-qm", "passed", "-m", "Trib-Evidence: good passed key=k run=2s")
	read := func() []Timing {
		t.Helper()
		s, err := f.snapshot("main", "main", false)
		if err != nil {
			t.Fatal(err)
		}
		return s.Stages[0].Timings
	}
	read()[0].Checks[0].Seconds = 99
	if got := read()[0].Checks[0].Seconds; got != 2 {
		t.Fatalf("another caller changed the timing to %v", got)
	}
	// The same Git history now belongs to a shared branch. Its direct
	// pushes no longer count, even if they populated the cache locally.
	shareFixture(t, f)
	if timings := read(); len(timings) != 0 {
		t.Fatalf("reused local evidence after adding a remote: %+v", timings)
	}
}
