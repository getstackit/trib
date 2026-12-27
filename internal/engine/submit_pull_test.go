package engine

import (
	"github.com/getstackit/trib/adapter"
	"testing"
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
