package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

func TestSelectedPullNeedsApprovalAndCurrentHead(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "one")
	tip := a.git("rev-parse", "HEAD")
	p := adapter.Pull{Branch: "work", Head: tip, Title: "Add one", Submit: true}
	for _, bad := range []adapter.Pull{p,
		{Branch: "work", Head: tip, Submit: true, Draft: true, Reviews: approved(tip)},
		{Branch: "work", Head: tip, Submit: true, Into: "other", Reviews: approved(tip)},
		{Branch: "work", Head: tip, Reviews: approved(tip)},
		{Branch: "work", Head: a.git("rev-parse", "HEAD~"), Submit: true, Reviews: approved(tip)},
	} {
		b.pulls(bad)
		b.mustTick()
		if q := a.queued(); len(q.Requests) > 0 {
			t.Fatal(q.Requests)
		}
	}
	p.Reviews = approved(tip)
	b.pulls(p)
	b.mustTick()
	if q := a.queued(); len(q.Requests) != 1 || q.Requests[0].autoPull != 1 {
		t.Fatal(q.Requests, b.out)
	}
	p.Reviews = nil
	b.pulls(p)
	b.mustTick()
	a.wantState("held", "approval")
	p.Reviews = approved(tip)
	b.pulls(p)
	b.mustTick()
	a.wantLanded("work")
}

func TestWithdrawSelectedPull(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "one")
	tip := a.git("rev-parse", "HEAD")
	p := adapter.Pull{Branch: "work", Head: tip, Submit: true, Reviews: approved(tip)}
	b.pulls(p)
	b.mustTick()
	p.Submit = false
	b.pulls(p)
	b.mustTick()
	if q := a.queued(); len(q.Requests) != 0 || len(q.Landed) != 0 {
		t.Fatal(q)
	}
}

func TestWithdrawSelectedPullDefersChangedBranch(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "one")
	tip := a.git("rev-parse", "HEAD")
	b.pulls(adapter.Pull{Branch: "work", Head: tip, Submit: true, Reviews: approved(tip)})
	b.mustTick()
	requests := b.queued().Requests
	if len(requests) != 1 || requests[0].autoPull == 0 {
		t.Fatal(requests)
	}

	// The branch moved after the watcher scanned it. Wait for a fresh
	// scan before acting on the withdrawal.
	a.git("commit", "--allow-empty", "-qm", "more work")
	a.git("push", "-q", "origin", "work")
	l := lander{Trib: b.Trib, branch: "main"}
	l.report.Pulls = &Pulls{}
	l.submitPulls(t.Context(), "origin/main", &unlanded{}, requests)
	if got := a.atRemote(requests[0].markerRef); got == "" || RequestID(got) != requests[0].marker {
		t.Fatalf("request changed before the next scan: %q", got)
	}
}

func TestCancelledOnThePullRequest(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "one")
	tip := a.git("rev-parse", "HEAD")
	p := adapter.Pull{Branch: "work", Head: tip}
	b.pulls(p)
	a.handOver() // by hand, so that nobody has selected it
	b.mustTick()
	a.wantState("held", "approval")

	p.Cancelled = time.Now().Add(-time.Hour)
	b.pulls(p)
	b.mustTick()
	a.wantState("held", "approval") // that was about what came before

	p.Cancelled = time.Now()
	p.Reviews = approved(tip)
	b.pulls(p)
	b.mustTick()
	b.mustTick()
	q := a.queued()
	if len(q.Requests) != 0 || len(q.Landed) != 0 {
		t.Fatal(q)
	}
	if next := q.Branches[0].Next; !strings.Contains(next, "somebody cancelled that on pull request #1") {
		t.Error(next)
	}
}

func TestAskedForAgainOnThePullRequest(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "broken")
	tip := a.git("rev-parse", "HEAD")
	p := adapter.Pull{Branch: "work", Head: tip, Submit: true, Reviews: approved(tip)}
	b.pulls(p)
	b.mustTick()
	b.mustTick()
	back := a.queued().Requests
	if len(back) != 1 || back[0].State != QueueStateReturned {
		t.Fatal(back, b.out)
	}
	b.mustTick()
	if got := a.queued().Requests; got[0].marker != back[0].marker {
		t.Fatal("nobody asked for that")
	}
	time.Sleep(time.Until(back[0].Time.Add(1100 * time.Millisecond))) // git has only seconds
	p.Again = back[0].Time
	b.pulls(p)
	b.mustTick()
	now := a.queued().Requests
	if len(now) != 1 || now[0].marker == back[0].marker || now[0].autoPull != 1 || now[0].Title != back[0].Title {
		t.Fatal(now, b.out)
	}
	for range 3 {
		b.mustTick()
	}
	if got := a.queued().Requests; len(got) != 1 || got[0].marker != now[0].marker || got[0].State != QueueStateReturned {
		t.Fatal("asking once is good for one more try", got)
	}
}
