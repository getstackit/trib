package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

// nobody says that no check has passed.
func nobody(string) attested { return attested{} }

func TestPublishForgeStatus(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "one")
	head := a.git("rev-parse", "HEAD")
	a.handOver()
	b.pulls(adapter.Pull{Branch: "work", Head: head})
	b.mustTick()
	sent := map[string]adapter.StatusRequest{}
	report := func() error {
		a.queued()
		return a.repo.sendProgress(t.Context(), "main", "https://example.com", time.Time{}, sent, nobody)
	}
	a.answers("pulls", `{"sent":true}`)
	if err := report(); err != nil || sent[head].State != "pending" || sent[head].Description != "Waits for an approval" {
		t.Fatal(err, sent)
	}
	a.answers("pulls", "invalid")
	if err := report(); err != nil {
		t.Fatal("repeated unchanged status", err)
	}
	b.pulls(adapter.Pull{Branch: "work", Head: head, Reviews: approved(head)})
	b.mustTick()
	if err := report(); err == nil || sent[head].State != "pending" {
		t.Fatal("lost failed update", err, sent)
	}
	a.answers("pulls", `{"sent":true}`)
	if err := report(); err != nil || sent[head].State != "success" {
		t.Fatal(err, sent)
	}
}
func TestPullsOutsideTheQueueHaveAStatusToo(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "one")
	head := a.git("rev-parse", "HEAD")
	b.pulls(adapter.Pull{Branch: "work", Head: head})
	b.mustTick()
	sent := map[string]adapter.StatusRequest{}
	a.answers("pulls", `{"sent":true}`)
	says := func(place, text string) {
		t.Helper()
		a.queued()
		if err := a.repo.sendProgress(t.Context(), "main", "https://example.com", time.Now().Add(-time.Hour), sent, nobody); err != nil {
			t.Fatal(err)
		}
		if got := sent[head]; got.Number != 1 || got.Place != place || !strings.Contains(got.Description, text) {
			t.Fatalf("got %+v, want %s: %s", got, place, text)
		}
	}
	says(adapter.PlaceApproval, "Waits for an approval")
	b.pulls(adapter.Pull{Branch: "work", Head: head, Reviews: approved(head)})
	b.mustTick()
	says(adapter.PlaceOutside, "It isn't queued")
	if sent[head].ApprovedBy == "" {
		t.Fatal("missing approver", sent)
	}
	a.handOver()
	says(adapter.PlaceLine, "Next in line")
	b.mustTick()
	a.wantLanded("work")
	says(adapter.PlaceLanded, "Landed on main as")

	clear(sent) // the watcher started again
	a.queued()
	if err := a.repo.sendProgress(t.Context(), "main", "https://example.com", time.Now().Add(-time.Hour), sent, nobody); err != nil || len(sent) != 1 || sent[head].Number != 1 || sent[head].Place != adapter.PlaceLanded {
		t.Fatal(sent, err)
	}
}

func TestWorkWithoutAPullHasNoStatus(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "one")
	a.handOver()
	b.mustTick()
	a.wantLanded("work")
	sent := map[string]adapter.StatusRequest{}
	a.answers("pulls", "invalid")
	if err := a.repo.sendProgress(t.Context(), "main", "https://example.com", time.Time{}, sent, nobody); err != nil || len(sent) != 0 {
		t.Fatal(sent, err)
	}
}

func TestStandingInTheQueue(t *testing.T) {
	q := &queueRead{Queue: &Queue{Worker: &Worker{Request: "x", Checks: []CheckStatus{{Name: "lint", Reused: true}, {Name: "unit", State: CheckStatePassed}, {Name: "slow", State: CheckStateRunning}}}}, report: &QueueReport{}}
	for _, tc := range []struct {
		req                         Request
		ahead                       int
		state, place, text, details string
	}{
		{Request{SHA: "x", State: QueueStateChecking}, 0, "pending", adapter.PlaceChecks, "2 of 3 checks passed", "lint: passed before\nunit: passed\nslow: running"},
		{Request{SHA: "y", State: QueueStateChecking}, 0, "pending", adapter.PlaceChecks, "Its checks are running", ""},
		{Request{SHA: "y", State: QueueStateWaiting}, 0, "pending", adapter.PlaceLine, "Next in line", ""},
		{Request{SHA: "y", State: QueueStateWaiting}, 2, "pending", adapter.PlaceLine, "In line behind 2 others", ""},
		{Request{SHA: "y", State: QueueStateReturned, Why: "unit failed", Next: "Fix it."}, 0, "failure", adapter.PlaceBack, "Handed back: unit failed", "unit failed\nFix it."},
		{Request{SHA: "y", State: QueueStateHeld, Reason: ReasonNeedsApproval, Pull: &Pull{State: "changed", By: []string{"ann"}}}, 0, "pending", adapter.PlaceApproval, "Changed since ann approved it, so it waits for another approval", ""},
		{Request{SHA: "y", State: QueueStateHeld, Why: "one has to land first"}, 0, "pending", adapter.PlaceLine, "Held: one has to land first", "one has to land first"},
	} {
		if got := standingOf(q, tc.req, tc.ahead); got != (standing{tc.state, tc.place, tc.text, tc.details}) {
			t.Errorf("got %+v, want %+v", got, tc)
		}
	}
}

func TestWhatAnAgentRanIsInTheStatus(t *testing.T) {
	a, b := withForge(t, "")
	a.branchOff("work", "origin/main")
	a.write("one", "")
	a.git("add", "one")
	if err := a.commitFor("main"); err != nil {
		t.Fatal(err, a.out)
	}
	a.git("commit", "-q", "--amend", "--no-edit", "--trailer", agentTrailer+": claude-code")
	a.git("push", "-q", "origin", "work")
	head := a.git("rev-parse", "HEAD")
	b.pulls(adapter.Pull{Branch: "work", Head: head})
	b.mustTick()
	a.queued()
	a.answers("pulls", `{"sent":true}`)
	sent := map[string]adapter.StatusRequest{}
	side := newTrib(a.repo, a.backend, a.out)
	if err := a.repo.sendProgress(t.Context(), "main", "https://example.com", time.Now(), sent, func(sha string) attested {
		got, err := side.attests(sha, "main")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}); err != nil {
		t.Fatal(err)
	}
	got := sent[head]
	if !strings.HasPrefix(got.Description, "Waits for an approval. ") || !strings.HasSuffix(got.Description, " checks already passed") ||
		!strings.Contains(got.Details, ", run by claude-code for "+short(head)) {
		t.Errorf("%+v", got)
	}
	t.Log(got.Description, got.Details)
}
