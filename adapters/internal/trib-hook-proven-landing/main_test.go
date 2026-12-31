package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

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
	cleanReport(t, git, "fast", docs, docs, docs, "[]")
	check(docs, adapter.PromotionPending, watcher)
	cleanReport(t, git, "fast", watcher, docs, docs, "[]")
	check(docs, adapter.PromotionPassed, watcher)
	git("update-ref", "-d", "refs/trib/live/fast")
	git("restore", "--staged", "report.json")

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

func cleanReport(t *testing.T, git func(...string) string, stage, build, commit, passed, failed string) {
	t.Helper()
	report(t, git, stage, fmt.Sprintf(`{"clean":{"verified_by":%q,"commit":%q,"passed":%q,"failed":%s}}`, build, commit, passed, failed))
}

func report(t *testing.T, git func(...string) string, stage, data string) {
	t.Helper()
	if err := os.WriteFile("report.json", []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "report.json")
	id := git("commit-tree", git("write-tree"), "-m", "clean verification")
	git("update-ref", "refs/trib/live/"+stage, id)
}

func TestSeparateProof(t *testing.T) {
	git := repository(t)
	git("commit", "--allow-empty", "-qm", "candidate")
	build := git("rev-parse", "HEAD")
	const ref = "refs/remotes/origin/main"
	git("update-ref", ref, build)
	req := adapter.PromotionRequest{Version: adapter.Version, Event: "promotion", Branch: "main", Commit: build}
	check := func(want adapter.PromotionVerdict, landing, verification string) {
		t.Helper()
		a, err := review(t.Context(), req)
		if err != nil || a.Verdict() != want || len(a.Needs) != 2 || string(a.Needs[0].State) != landing ||
			!strings.HasPrefix(string(a.Needs[1].State)+" "+a.Needs[1].Reason, verification) {
			t.Fatalf("want %s, landing %s and verification %s, got %+v, %v", want, landing, verification, a, err)
		}
	}
	check(adapter.PromotionPending, "waiting", "waiting")
	cleanReport(t, git, "fast", build, build, build, "[]")
	check(adapter.PromotionPending, "waiting", "passed")
	git("commit", "--allow-empty", "-qm", "work")
	side := git("rev-parse", "HEAD")
	land := func(trailer string) string {
		t.Helper()
		id := git("commit-tree", "HEAD^{tree}", "-p", ref, "-p", side, "-m", "Land work\n\nTrib-Landed: work trib="+build+" "+trailer)
		git("update-ref", ref, id)
		return id
	}
	land("checked=bad")
	check(adapter.PromotionPending, "waiting", "passed")
	tip := land("checked=0")
	check(adapter.PromotionPassed, "passed", "passed Production ran it in fast")
	// Neither another build, a side branch, nor a retained pass on an older
	// commit proves that this watcher ran a successful clean verification.
	for _, c := range []struct{ watcher, commit, passed, failed string }{
		{side, tip, tip, "[]"}, {"", tip, tip, "[]"}, {build, side, side, "[]"},
		{build, tip, build, "[]"}, {build, tip, tip, `["test"]`}, {build, "", "", "[]"},
	} {
		cleanReport(t, git, "fast", c.watcher, c.commit, c.passed, c.failed)
		check(adapter.PromotionPending, "passed", "waiting")
	}
	cleanReport(t, git, "soak", build, tip, tip, "[]")
	check(adapter.PromotionPassed, "passed", "passed Production ran it in soak")

	// A full check that runs now is named, unless another build runs it or went quiet.
	for _, c := range []struct {
		by, want string
		updated  time.Time
	}{{build, "running", time.Now()}, {side, "waiting", time.Now()}, {build, "waiting", time.Now().Add(-time.Hour)}} {
		git("update-ref", "-d", "refs/trib/live/soak")
		report(t, git, "fast", fmt.Sprintf(`{"updated":%q,"cleaning":{"commit":%q,"by":%q,"started":%q,"check":"test","done":2,"of":5}}`,
			c.updated.Format(time.RFC3339), tip, c.by, c.updated.Format(time.RFC3339)))
		check(adapter.PromotionPending, "passed", c.want)
	}
}
