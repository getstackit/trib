package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
)

func repository(t *testing.T) func(...string) string {
	t.Helper()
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
	return git
}

func TestReview(t *testing.T) {
	git := repository(t)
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

func TestProductionCheckedAnEquivalentRelease(t *testing.T) {
	git := repository(t)
	commit := func(name, text string) string {
		t.Helper()
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", name)
		git("commit", "-qm", name)
		return git("rev-parse", "HEAD")
	}
	const policy = "checks: {test: echo ok}\nstages: [{name: fast, checks: [test]}]\n"
	watcher := commit("trib.yaml", "ignore: ['*.md']\n"+policy)
	git("tag", "env/production", watcher)
	req := adapter.PromotionRequest{Version: adapter.Version, Event: "promotion", Branch: "main", Config: git("rev-parse", "HEAD:trib.yaml")}
	const ref = "refs/remotes/origin/main"
	check := func(candidate string, want adapter.PromotionVerdict, build string) {
		t.Helper()
		req.Commit = candidate
		answer, err := review(t.Context(), req)
		if err != nil || answer.Verdict() != want || !strings.Contains(answer.Reason, build[:8]) {
			t.Fatalf("reviewing %.8s, want %s mentioning %.8s, got %+v, %v", candidate, want, build, answer, err)
		}
	}
	git("switch", "-qc", "docs")
	side := commit("README.md", "docs")
	git("switch", "-q", "main")
	git("merge", "--no-ff", "-qm", "Land docs\n\nTrib-Landed: docs trib="+watcher+" checked=0", side)
	docs := git("rev-parse", "HEAD")
	git("update-ref", ref, docs)
	check(docs, adapter.PromotionPending, watcher)

	// The checked landing itself can be the ignored change under review.
	git("switch", "-qc", "notes")
	notes := commit("RELEASES.md", "notes")
	git("switch", "-q", "main")
	git("merge", "--no-ff", "-qm", "Land notes\n\nTrib-Landed: notes trib="+watcher+" checked=1", notes)
	candidate := git("rev-parse", "HEAD")
	git("update-ref", ref, candidate)
	check(docs, adapter.PromotionPassed, watcher)
	check(candidate, adapter.PromotionPassed, watcher)

	// A merged side branch is not a production predecessor, even if it
	// only touched ignored files and recorded a checked landing.
	git("tag", "-f", "env/production", side)
	proof := git("commit-tree", "HEAD^{tree}", "-p", candidate, "-p", side, "-m", "Land work\n\nTrib-Landed: work trib="+side+" checked=1")
	git("update-ref", ref, proof)
	check(candidate, adapter.PromotionPending, candidate)
	git("tag", "-f", "env/production", watcher)

	// No later change or revert can extend an earlier watcher's proof.
	code := commit("program", "new")
	git("revert", "--no-edit", code)
	revert := git("rev-parse", "HEAD")
	git("update-ref", ref, revert)
	check(code, adapter.PromotionPending, code)
	check(revert, adapter.PromotionPending, revert)
	// The policy under review decides what is ignored, even in an older checkout.
	commit("trib.yaml", policy)
	req.Config = git("rev-parse", "HEAD:trib.yaml")
	check(candidate, adapter.PromotionPending, candidate)
}
