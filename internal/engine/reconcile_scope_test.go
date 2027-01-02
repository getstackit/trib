package engine

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestReconcileScopeAcrossClones(t *testing.T) {
	a, b := twoMachines(t)
	ctx := t.Context()
	advertiseCoordination(t, b)
	if _, err := b.ReconcileScope(ctx, "main", "cart", 0); err == nil {
		t.Fatal("unknown scope succeeded")
	}
	a.work("api", "one", "")
	if err := a.StartScoped(ctx, "main", "API", "cart"); err != nil {
		t.Fatal(err)
	}
	check := func(state string) {
		t.Helper()
		rows, err := b.ReconcileScope(ctx, "main", "cart", 0)
		if err != nil || len(rows) != 1 || rows[0].Branch != "api" || rows[0].State != state {
			t.Fatal(rows, err)
		}
	}
	check("unsubmitted")
	a.handOver()
	a.work("other", "two", "")
	if err := a.Land(ctx, "main", LandOptions{Scope: "cart2", Wait: WaitOptions{NoWait: true}}); err != nil {
		t.Fatal(err)
	}
	check("queued")
	if _, err := a.ReconcileScope(ctx, "main", "cart", time.Millisecond); !errors.Is(err, PendingError("work in this scope is still pending")) {
		t.Fatal(err)
	}
	b.mustTick()
	a.git("push", "-q", "origin", ":refs/heads/api")
	check("landed")
	rows, err := a.ReconcileScope(ctx, "main", "cart", time.Second)
	if err != nil || len(rows) != 1 || rows[0].State != "landed" {
		t.Fatal(rows, err)
	}
}

func TestScopeNeedsCompleteMetadata(t *testing.T) {
	a, b := stackedOn(t, "test")
	ctx := t.Context()
	advertiseCoordination(t, b)
	a.work("api", "one", "")
	a.says(`{"branches":[{"name":"api","on":"main","scope":"cart"}]}`)
	if rows, err := a.ReconcileScope(ctx, "main", "cart", 0); err != nil || len(rows) != 1 || rows[0].State != "unsubmitted" {
		t.Fatal(rows, err)
	}
	if err := a.Land(ctx, "main", LandOptions{Scope: "native", Wait: WaitOptions{NoWait: true}}); err != nil {
		t.Fatal(err)
	}
	a.says("unavailable")
	rows, err := a.ReconcileScope(ctx, "main", "native", time.Second)
	if err == nil || !strings.Contains(err.Error(), "incomplete") || len(rows) != 1 || rows[0].Branch != "api" {
		t.Fatal(rows, err)
	}
}

func TestScopeWaitRequiresSameWork(t *testing.T) {
	a, _ := twoMachines(t)
	base := a.git("rev-parse", "HEAD")
	a.work("api", "one", "")
	first := a.git("rev-parse", "HEAD")
	a.write("two", "")
	a.recordStaged("second")
	next := a.git("rev-parse", "HEAD")
	waiting := []BranchProgress{{Branch: "api", SHA: first, State: "queued"}}
	for _, rev := range []string{base, first, next} {
		err := a.repo.checkScopeProgress("cart", waiting, []BranchProgress{{Branch: "api", SHA: rev, State: "landed"}})
		if (err != nil) != (rev == base) {
			t.Fatal(rev, err)
		}
	}
}
