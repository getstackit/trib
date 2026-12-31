package engine

import (
	"errors"
	"testing"
	"time"
)

func returnedRepair(t *testing.T) (*fixture, *fixture) {
	t.Helper()
	a, b := twoMachines(t)
	a.by = agent("codex", "original")
	a.work("topic", "broken", "")
	a.handOver()
	b.mustTick()
	return a, b
}

func TestRepairHandoff(t *testing.T) {
	a, b := returnedRepair(t)
	ctx := t.Context()
	next := RepairOptions{Next: true, By: "spare", Duration: time.Hour}
	if _, err := b.ChangeRepair(ctx, "main", next); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("took active work: %v", err)
	}
	release := RepairOptions{Branch: "topic", Release: true, Duration: RepairTime}
	q, err := a.ChangeRepair(ctx, "main", release)
	if err != nil || !q.Repair.Available {
		t.Fatalf("release: %+v, %v", q.Repair, err)
	}
	q, err = b.ChangeRepair(ctx, "main", next)
	if err != nil || q.Repair.Owner != "spare" || q.Repair.Available {
		t.Fatalf("claim: %+v, %v", q.Repair, err)
	}
	if _, err := a.ChangeRepair(ctx, "main", release); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("released another's claim: %v", err)
	}
	renew := RepairOptions{Branch: "topic", By: "spare", Duration: 2 * time.Hour}
	longer, err := b.ChangeRepair(ctx, "main", renew)
	if err != nil || !longer.Repair.Until.After(q.Repair.Until) {
		t.Fatalf("renew: %+v %v", longer.Repair, err)
	}
	if err := a.Land(ctx, "main", LandOptions{Again: true, Wait: WaitOptions{NoWait: true}}); err != nil {
		t.Fatal(err)
	}
	b.mustTick()
	list, err := b.Failures(ctx, "main")
	if err != nil || len(list) != 1 || list[0].Repair.Request == q.Repair.Request || list[0].Repair.Owner != "codex/original" {
		t.Fatalf("old claim survived retry: %+v %v", list, err)
	}
}

func TestRepairLease(t *testing.T) {
	a, b := returnedRepair(t)
	ctx := t.Context()
	s, err := a.Snapshot(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	old := s.Queue.Requests[0]
	if old.Repair == nil || old.Repair.Owner != "codex/original" {
		t.Fatalf("initial owner: %+v", old.Repair)
	}
	if err := a.repo.repairs("main", s.Queue, old.Repair.Until); err != nil || !s.Queue.Requests[0].Repair.Available {
		t.Fatalf("expiry: %v", err)
	}
	if _, err := b.ChangeRepair(ctx, "main", RepairOptions{By: old.Repair.Owner, Branch: "topic", Duration: time.Hour}); err != nil {
		t.Fatal(err)
	}
	if err := a.repo.saveRepair(ctx, "main", s.Queue, old, Repair{Request: old.id(), Owner: "stale", Until: time.Now().Add(time.Hour)}); err == nil {
		t.Fatal("a stale update replaced the claim")
	}
	list, err := a.Failures(ctx, "main")
	if err != nil || len(list) != 1 || list[0].Repair.Owner != "codex/original" {
		t.Fatalf("claim lost: %+v, %v", list, err)
	}
}

func TestRepairSelection(t *testing.T) {
	for _, q := range []Request{{Reason: ReasonPullClosed}, {Reason: ReasonNoAnswer}, {Reason: ReasonNeedsApproval}, {Reason: ReasonConflict, Of: "later"}, {Reason: ReasonCheckFailed, Combines: true}} {
		if q.repairable() {
			t.Fatalf("automatic repair of %+v", q)
		}
	}
}
