package engine

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRetryHistoryStaysLocal(t *testing.T) {
	f := newFixture(t)
	f.checking("echo ran >>LOG; echo transient; test $(wc -l <LOG) -gt 2")
	f.git("commit", "-q", "-m", "add check")
	f.write("a", "")
	if err := f.Commit(t.Context(), CommitOptions{}, []string{"-m", "recover"}); err != nil {
		t.Fatal(err)
	}
	path, err := f.repo.ownFile("retries")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("retry file: %v, %v", info, err)
	}
	r, err := f.Retries(t.Context(), "main")
	if err != nil || len(r.Local) != 1 || len(r.Commit) != 2 {
		t.Fatalf("%+v, %v", r, err)
	}
	a := r.Local[0].Attempts
	if len(a) != 4 || a[0].Passed || a[1].Passed || !a[2].Base || !a[2].Passed || a[3].Base || !a[3].Passed || !strings.Contains(a[0].Output, "transient") || r.Commit[1].Recovered != 1 || r.Commit[0].Recovered != 0 {
		t.Fatal(r)
	}
	if strings.Contains(f.git("log", "-1", "--format=%B"), "transient") {
		t.Fatal("published diagnostic output")
	}
	if other, err := f.repo.localRetries("other", time.Time{}); err != nil || len(other) > 0 {
		t.Fatal(other, err)
	}
}

func TestRetryReportSeparatesReplaysAndUnchangedHandbacks(t *testing.T) {
	at := time.Now()
	local := []LocalRetries{
		{Time: at, Check: "a", Attempts: []LocalAttempt{{Output: "no space left on device"}, {Seconds: 2}, {Base: true, Passed: true, Seconds: 3}, {Passed: true, Seconds: 4}}},
		{Time: at, Check: "b", Attempts: []LocalAttempt{{}, {Passed: true, Seconds: 1}}},
	}
	past := []*pastCommit{{when: at, sha: "merge", message: "landed\n\nTrib-Landed: work request=tip waited=1s\n", proofs: []evidence{{check: "a", key: "a", failed: 1}, {check: "b", key: "b", failed: 2}}}}
	events := []Event{
		{Kind: WorkReturned, Commit: "tip", Checks: []string{"a"}},
		{Kind: WorkReturned, Commit: "other", Checks: []string{"b"}},
		{Kind: WorkReturned, Commit: "conflict"},
		{Kind: CheckFailed, Run: "one", Commit: "tip", Check: "a"},
		{Kind: CheckPassed, Run: "one", Commit: "other", Check: "a", Seconds: 5},
		{Kind: CheckPassed, Run: "one", Commit: "tip", Check: "a", Seconds: 6},
		{Kind: CheckPassed, Run: "one", Commit: "tip", Check: "a", Seconds: 3},
		{Kind: CheckFailed, Commit: "merge", Check: "a"},
		{Kind: EvidenceDisproved, Commit: "merge", Check: "a"},
	}
	r := retryReport(time.Time{}, local, past, events)
	if r.Recovered[1] != 1 || r.Recovered[2] != 1 || len(r.Groups) != 2 || len(r.After) != 1 || r.After[0].Hint == "" || len(r.After[0].Checks) != 1 || r.Returned != 2 || !slices.Equal(r.Unchanged, []string{"tip"}) {
		t.Fatal(r)
	}
	if len(r.Landing) != 1 || r.Landing[0] != (RetryRate{2, 1, 1, 6}) || !slices.Equal(r.Commit, []RetryRate{{2, 2, 1, 3}, {3, 1, 1, 4}}) || r.BaseSeconds != 3 {
		t.Fatal(r)
	}
	if !slices.ContainsFunc(r.Groups, func(g FailureGroup) bool { return strings.Contains(g.Hint, "inodes") }) {
		t.Fatal(r.Groups)
	}
}

// Each filtered check gets a synthetic commit for its subset of the tree,
// even when it is comparing with the base. The invocation is shared.
func TestRetryComparisonsWithFilteredFiles(t *testing.T) {
	f := newFixture(t)
	f.write("a", "before")
	f.write("b", "before")
	f.write("trib.yaml", `checks:
  one:
    files: [a]
    run: grep before a
  two:
    files: [b]
    run: grep before b
stages:
  - name: fast
    checks: [one, two]
`)
	f.git("commit", "-q", "-m", "checks")
	f.write("a", "changed")
	f.write("b", "changed")
	f.refused("both fail")
	r, err := f.Retries(t.Context(), "main")
	if err != nil || len(r.Local) != 2 || len(r.Groups) != 1 || len(r.Commit) != 3 {
		t.Fatalf("%+v, %v", r, err)
	}
	for _, h := range r.Local {
		if len(h.Attempts) != 5 || !h.Attempts[2].Base || !h.Attempts[2].Passed || h.Attempts[3].Base {
			t.Fatal(h)
		}
	}
	for _, rate := range r.Commit {
		if rate.Tried != 2 || rate.Recovered != 0 {
			t.Fatal(rate)
		}
	}
}
