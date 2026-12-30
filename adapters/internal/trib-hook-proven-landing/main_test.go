package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
)

func TestReview(t *testing.T) {
	t.Chdir(t.TempDir())
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "trib@localhost")
	git("commit", "--allow-empty", "-qm", "candidate")
	candidate := git("rev-parse", "HEAD")
	req := adapter.PromotionRequest{Version: adapter.Version, Event: "promotion", Commit: candidate, Branch: "main"}
	if _, err := review(t.Context(), req); err == nil {
		t.Fatal("missing remote branch should leave the question unanswered")
	}
	const ref = "refs/remotes/origin/main"
	git("update-ref", ref, candidate)
	check := func(want adapter.PromotionVerdict) {
		t.Helper()
		a, err := review(t.Context(), req)
		if err != nil || a.Verdict() != want || a.Reason == "" {
			t.Fatalf("want %s, got %+v, %v", want, a, err)
		}
	}
	check(adapter.PromotionPending)
	git("commit", "--allow-empty", "-qm", "work")
	work := git("rev-parse", "HEAD")
	land := func(trailer string) {
		t.Helper()
		id := git("commit-tree", "HEAD^{tree}", "-p", ref, "-p", work, "-m", "Land work\n\nTrib-Landed: work "+trailer)
		git("update-ref", ref, id)
	}
	land("trib=" + work + " checked=3")
	land("trib=" + candidate + " checked=0")
	land("trib=" + candidate + " checked=bad")
	land("trib=" + candidate + " checked=1 checked=0")
	land("trib=" + candidate + " checked=1 trib=" + work)
	land("trib=" + candidate + "\nTrib-Landed: other checked=2")
	land("trib=" + candidate + " checked=0\nTrib-Landed: other trib=" + work + " checked=2")
	git("config", "user.email", "someone@example.com")
	land("trib=" + candidate + " checked=1")
	check(adapter.PromotionPending)
	git("config", "user.email", "trib@localhost")
	land("checked=1 run=example trib=" + candidate)
	check(adapter.PromotionPassed)
}
