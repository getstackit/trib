package engine

import (
	"fmt"
	"slices"
	"testing"
)

func TestBatchPolicy(t *testing.T) {
	var b batchPolicy
	waiting := []Request{{SHA: "a"}, {SHA: "b"}, {SHA: "c"}, {SHA: "d"}}
	a := &attempt{head: "base", tree: "merged", work: waiting, failed: make([]plannedCheck, 1)}
	b, action := b.afterFailedLanding(a)
	if action != splitBatch {
		t.Fatal("expected bisection")
	}
	first := b.choose("base", waiting, nil)
	if len(first) != 2 || first[0].SHA != "a" || first[1].SHA != "b" || waiting[2].SHA != "c" {
		t.Fatal("wrong half or mutated queue")
	}
	b.accept(first)
	b.retain(waiting[3:])
	if next := b.choose("base", waiting[3:], nil); len(next) != 1 || next[0].SHA != "d" {
		t.Fatal("withdrawn request blocked remaining work")
	}
	b, action = b.afterFailedLanding(&attempt{work: waiting[3:]})
	if action != rejectSingle || b.limit != 2 {
		t.Fatalf("after rejection: %+v", b)
	}
	b.accept(first)
	if b.limit != 4 {
		t.Fatalf("limit = %d", b.limit)
	}
	a.before = []string{"test"}
	b, action = b.afterFailedLanding(a)
	if action != isolateFixes || len(b.choose("base", waiting, nil)) != 1 || len(b.choose("fixed", waiting, nil)) != 4 {
		t.Fatal("isolation should end when the target moves")
	}
}

func TestBatchFailureDecision(t *testing.T) {
	b := batchPolicy{recovery: batchSearch{suspects: []string{"one"}, failed: []EvidenceKey{"previous", "other"}}}
	for _, test := range []struct {
		name   string
		size   int
		key    EvidenceKey // of what failed
		twice  bool
		before []string
		want   failureDecision
	}{
		{"possible fluke", 1, "new", false, nil, confirmThenInvestigate},
		{"already confirmed", 1, "new", true, nil, investigateEnvironment},
		{"failed in earlier batch", 1, "previous", false, nil, investigateEnvironment},
		{"broken branch", 1, "new", false, []string{"build"}, investigateEnvironment},
		{"split batch first", 2, "new", false, nil, splitFirst},
		{"batch on broken branch", 2, "new", false, []string{"build"}, investigateEnvironment},
	} {
		a := &attempt{work: []Request{{SHA: "one"}, {SHA: "two"}}[:test.size], failed: []plannedCheck{{key: test.key}}, before: test.before}
		if got := b.afterFailure(a, test.twice); got != test.want {
			t.Errorf("%s: got %+v, want %+v", test.name, got, test.want)
		}
	}
}

func TestBatchLandsWhatIsClearedFirst(t *testing.T) {
	var b batchPolicy
	waiting := []Request{{SHA: "a"}, {SHA: "b"}, {SHA: "c"}, {SHA: "d"}, {SHA: "new"}}
	b, _ = b.afterFailedLanding(&attempt{work: waiting[:4], suspects: waiting[1:3], failed: make([]plannedCheck, 1)})
	first := b.choose("base", waiting, nil)
	if len(first) != 2 || first[0].SHA != "a" || first[1].SHA != "d" {
		t.Fatalf("first %+v", first)
	}
	b.accept(first)
	if next := b.choose("base", waiting[1:], nil); len(next) != 1 || next[0].SHA != "b" {
		t.Fatalf("then %+v", next)
	}
}

func TestFailedLandingPolicy(t *testing.T) {
	for _, tc := range []struct {
		name           string
		size, previous int
		action         landingAction
		limit          int
	}{
		{"single on healthy target", 1, 0, rejectSingle, 4},
		{"single on broken target", 1, 1, rejectSingle, 8},
		{"only inherited failures", 2, 2, isolateFixes, 8},
		{"some new failures", 2, 1, splitBatch, 8},
		{"all new failures", 2, 0, splitBatch, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := batchPolicy{limit: 8, recovery: batchSearch{suspects: []string{"old"}, cleared: []string{"prior"}, failed: []EvidenceKey{"prior-key"}}}
			a := &attempt{head: "target", work: []Request{{SHA: "a"}, {SHA: "b"}}[:tc.size], before: []string{"test", "lint"}[:tc.previous], failed: []plannedCheck{{key: "test"}, {key: "lint"}}}
			next, action := b.afterFailedLanding(a)
			if action != tc.action || next.limit != tc.limit {
				t.Fatalf("action %d, next %+v", action, next)
			}
			if b.limit != 8 || b.search().suspects[0] != "old" || b.search().cleared[0] != "prior" || b.search().failed[0] != "prior-key" {
				t.Fatalf("changed live policy: %+v", b)
			}
		})
	}
}

func TestOneBadPieceOnlyHalvesTheBatch(t *testing.T) {
	line := make([]Request, 40)
	for i := range line {
		line[i].SHA = fmt.Sprint(i)
	}
	// land tries what comes next, and takes it out of line if it lands or is the one to blame.
	land := func(b *batchPolicy, waiting []Request, bad string) (tried int, left []Request) {
		work := b.choose("base", waiting, nil)
		if contains(work, bad) {
			*b, _ = b.afterFailedLanding(&attempt{work: work, failed: make([]plannedCheck, 1)})
			if len(work) > 1 {
				return len(work), waiting
			}
		} else {
			b.accept(work)
		}
		return len(work), slices.DeleteFunc(slices.Clone(waiting), func(q Request) bool { return contains(work, q.SHA) })
	}
	try := func(b *batchPolicy, waiting []Request, bad string, want ...int) []Request {
		t.Helper()
		var tried []int
		for range want {
			var n int
			n, waiting = land(b, waiting, bad)
			tried = append(tried, n)
		}
		if !slices.Equal(tried, want) {
			t.Fatalf("tried %v, want %v", tried, want)
		}
		return waiting
	}
	// The second of 18 is bad, as on 2026-12-25, when 2 came next.
	var b batchPolicy
	try(&b, line[:18], "1", 18, 9, 4, 2, 1, 1, 9, 7)

	// Each batch has a bad one, so they get smaller.
	b = batchPolicy{ceiling: 32}
	left := try(&b, line, "0", 32, 16, 8, 4, 2, 1)
	left = try(&b, left, "1", 16, 8, 4, 2, 1)
	left = try(&b, left, "2", 8, 4, 2, 1)
	left = try(&b, left, "3", 4, 2, 1)
	left = try(&b, left, "4", 2, 1)
	// And bigger again once they pass.
	try(&b, left, "", 2, 4, 8, 16, 5)

	// Whatever fails outside of a search says nothing about the size of that.
	b = batchPolicy{limit: 8, recovery: batchSearch{size: 30, suspects: []string{"x", "y"}}}
	if b, _ = b.afterFailedLanding(&attempt{work: line[:1], failed: make([]plannedCheck, 1)}); b.limit != 4 {
		t.Fatalf("limit = %d", b.limit)
	}
}

func TestBatchesDoNotCutAStack(t *testing.T) {
	var line []Request
	below := map[string][]Request{}
	for _, sha := range []string{"a", "s1", "s2", "s3", "b", "s4"} {
		if sha[0] == 's' {
			for _, q := range line {
				if q.SHA[0] == 's' {
					below[sha] = append(below[sha], q)
				}
			}
		}
		line = append(line, Request{SHA: sha})
	}
	for limit, want := range map[int]int{1: 1, 2: 4, 3: 4, 4: 4, 5: 6} {
		b := batchPolicy{limit: limit}
		if got := len(b.choose("base", line, below)); got != want {
			t.Errorf("with a limit of %d, took %d, want %d", limit, got, want)
		}
	}
	// On a broken branch, what mends it has to be told apart.
	if got := (batchPolicy{limit: 2, recovery: brokenTarget{head: "base"}}).choose("base", line[1:], below); len(got) != 1 {
		t.Errorf("took %d on a broken branch", len(got))
	}
	// A long stack doesn't go beyond what may ever land together, and its failure doesn't
	// raise the limit.
	var long []Request
	for i := range DefaultBatch + 8 {
		sha := fmt.Sprint(i)
		below[sha] = slices.Clone(long)
		long = append(long, Request{SHA: sha})
	}
	b := batchPolicy{limit: 2}
	work := b.choose("base", long, below)
	if len(work) != DefaultBatch {
		t.Errorf("took %d of a long stack", len(work))
	}
	b, _ = b.afterFailedLanding(&attempt{work: work, failed: make([]plannedCheck, 1)})
	if b, _ = b.afterFailedLanding(&attempt{work: work[:1], failed: make([]plannedCheck, 1)}); b.limit != 2 {
		t.Errorf("limit = %d after a stack failed", b.limit)
	}
}

func TestBatchCeilingAndRecovery(t *testing.T) {
	line := make([]Request, 130)
	for i := range line {
		line[i].SHA = fmt.Sprint(i)
	}
	for ceiling, want := range map[int]int{0: 64, 1: 1, 7: 7, -1: 130} {
		b := batchPolicy{ceiling: ceiling}
		take := func(n int) {
			t.Helper()
			if got := len(b.choose("base", line, nil)); got != n {
				t.Fatalf("ceiling %d took %d, want %d", ceiling, got, n)
			}
		}
		take(want)
		b, _ = b.afterFailedLanding(&attempt{work: line[:want]})
		b, _ = b.afterFailedLanding(&attempt{work: line[:1]})
		take(max(1, want/2))
		for range 2 {
			b.accept(line[:1])
		}
		take(want)
	}
}

func TestRetryStartsWithAWaitingParent(t *testing.T) {
	other, root, parent, child := Request{SHA: "other"}, Request{SHA: "root"}, Request{SHA: "parent"}, Request{SHA: "child"}
	waiting := []Request{other, root, parent, child}
	below := map[string][]Request{parent.SHA: {root}, child.SHA: {parent, root}}
	for _, b := range []batchPolicy{
		{recovery: batchSearch{suspects: []string{child.SHA}}},
		{recovery: batchSearch{cleared: []string{child.SHA}, suspects: []string{parent.SHA}}},
	} {
		got := b.choose("head", waiting, below)
		if len(got) != 1 || got[0].SHA != root.SHA {
			t.Fatalf("retry must start at the bottom of the stack, got %v", got)
		}
		b.accept(got)
		got = b.choose("next", []Request{other, parent, child}, map[string][]Request{child.SHA: {parent}})
		if len(got) != 1 || got[0].SHA != parent.SHA {
			t.Fatalf("retry skipped the remaining parent, got %v", got)
		}
		b.accept(got)
		got = b.choose("last", []Request{other, child}, nil)
		if len(got) != 1 || got[0].SHA != child.SHA {
			t.Fatalf("lost the child after landing its parents, got %v", got)
		}
	}
}

func TestBatchRecoveryScopesEarlierFailures(t *testing.T) {
	work := []Request{{SHA: "one"}, {SHA: "two"}}
	failed := []plannedCheck{{key: "same"}}
	original := &attempt{work: work, failed: failed, run: Run{ID: "original"}, suspects: work[:1]}
	start := func() batchPolicy {
		b, _ := (batchPolicy{}).afterFailedLanding(original)
		return b
	}
	decision := func(b batchPolicy, sha string) failureDecision {
		return b.afterFailure(&attempt{work: []Request{{SHA: sha}}, failed: failed}, false)
	}
	b := start()
	if b.source("base", work) != "original" || decision(b, "one") != investigateEnvironment || decision(b, "other") != confirmThenInvestigate {
		t.Fatal("a batch failure should only confirm the same input for affected work")
	}
	b.accept(work[1:])
	if b.source("next", work[:1]) != "original" || decision(b, "two") != confirmThenInvestigate {
		t.Fatal("landing cleared work lost the search or kept the cleared request")
	}
	b.retain(nil)
	if b.recovery != nil || decision(b, "one") != confirmThenInvestigate {
		t.Fatal("a withdrawal left stale evidence")
	}
	b = start()
	b.accept(work)
	if b.recovery != nil || b.source("next", work) != "" {
		t.Fatal("completed search still active")
	}
	b = start()
	b.unanswered("timeout", work)
	if b.source("base", work) != "timeout" || decision(b, "one") != confirmThenInvestigate {
		t.Fatal("unanswered work inherited failed evidence")
	}
	b, _ = start().afterFailedLanding(&attempt{head: "base", run: Run{ID: "broken"}, work: work, failed: failed, before: []string{"build"}})
	if b.search().active() || b.source("base", work) != "broken" || b.source("next", work) != "" || decision(b, "one") != confirmThenInvestigate {
		t.Fatal("isolation retained the previous search or followed a new head")
	}
}
