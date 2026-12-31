package engine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/protocol"
)

func TestFixDispatch(t *testing.T) {
	a, b := returnedRepair(t)
	ctx := t.Context()
	o := FixOptions{Adapter: "capture", Limit: 1}
	file := filepath.Join(t.TempDir(), "input")

	install(t, "trib-fix-capture", `#!/bin/sh
cat >> `+quote(file)+`
echo '{"accepted":true}'`)
	if err := a.FixNext(ctx, "main", o); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("sent active work: %v", err)
	}
	release := RepairOptions{Branch: "topic", Release: true, Duration: RepairTime}
	given, err := a.ChangeRepair(ctx, "main", release)
	if err != nil {
		t.Fatal(err)
	}
	before := a.atRemote("refs/heads/" + protocol.RepairBranch("main"))
	o.Preview = true
	if err := b.FixNext(ctx, "main", o); err != nil {
		t.Fatal(err)
	}
	wantAll(t, b.out.String(), "would send topic", "check-failed")
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) || a.atRemote("refs/heads/"+protocol.RepairBranch("main")) != before {
		t.Fatal("preview launched or claimed work")
	}
	o.Preview = false
	if err := b.FixNext(ctx, "main", o); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var in adapter.FixRequest
	if err := json.Unmarshal(data, &in); err != nil {
		t.Fatal(err)
	}
	var card FailureCard
	if err := json.Unmarshal(in.Card, &card); err != nil {
		t.Fatal(err)
	}
	if in.Ask != "fix" || in.Version != 1 || in.Request != string(given.id()) || in.Commit != given.SHA || in.Branch != "topic" || in.Target != "main" || !strings.HasPrefix(in.Owner, "fix/capture/") || in.Until.Before(time.Now()) || card.Request != given.id() || card.Check == "" {
		t.Fatalf("dispatch %s", data)
	}
	release.By = in.Owner
	if _, err := a.ChangeRepair(ctx, "main", release); err != nil {
		t.Fatal(err)
	}
	if err := a.FixNext(ctx, "main", o); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("duplicate dispatch %v", err)
	}
	wantAll(t, a.out.String(), "already dispatched")
	if err := a.Land(ctx, "main", LandOptions{Again: true, Wait: WaitOptions{NoWait: true}}); err != nil {
		t.Fatal(err)
	}
	b.mustTick()
	release.By = ""
	if _, err := a.ChangeRepair(ctx, "main", release); err != nil {
		t.Fatal(err)
	}
	if err := b.FixNext(ctx, "main", o); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("exceeded budget %v", err)
	}
	wantAll(t, b.out.String(), "needs a person", "daily repair limit")
	if more, err := os.ReadFile(file); err != nil || string(data) != string(more) {
		t.Fatal("launched another repair")
	}
}

func TestFixUnknownOutcome(t *testing.T) {
	a, b := returnedRepair(t)
	ctx := t.Context()
	o := FixOptions{Adapter: "silent", Limit: 2}
	release := RepairOptions{Branch: "topic", Release: true, Duration: RepairTime}
	if _, err := a.ChangeRepair(ctx, "main", release); err != nil {
		t.Fatal(err)
	}
	install(t, "trib-fix-silent", "#!/bin/sh\necho '{}'\n")
	if err := a.FixNext(ctx, "main", o); err == nil || !strings.Contains(err.Error(), "unknown dispatch outcome") {
		t.Fatalf("ambiguous response: %v", err)
	}
	list, err := b.Failures(ctx, "main")
	if err != nil || len(list) != 1 || list[0].Repair.Available {
		t.Fatalf("lost lease: %v %v", list, err)
	}
	release.By = list[0].Repair.Owner
	if _, err := b.ChangeRepair(ctx, "main", release); err != nil {
		t.Fatal(err)
	}
	if err := b.FixNext(ctx, "main", o); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("retried unknown dispatch: %v", err)
	}
}

func TestFixBudget(t *testing.T) {
	now := time.Now()
	h := fixHistory{Updates: map[RequestID]fixAttempt{"old": {Branch: "topic", Time: now.Add(-24 * time.Hour)}, "other": {Branch: "other", Time: now}}}
	if h.hold(Request{Branch: "topic", marker: "fresh"}, now, 1) != "" || h.hold(Request{Branch: "topic", marker: "old"}, now, 1) == "" {
		t.Fatal("only a new handover should be eligible after a day")
	}
}

func TestRepairStaleHandover(t *testing.T) {
	a, b := returnedRepair(t)
	ctx := t.Context()
	s, err := b.Snapshot(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	req := s.Queue.Requests[0]
	if err := a.Land(ctx, "main", LandOptions{Again: true, Wait: WaitOptions{NoWait: true}}); err != nil {
		t.Fatal(err)
	}
	if err := b.repo.recordFix(ctx, "main", fixHistory{Updates: map[RequestID]fixAttempt{}}, req, *req.Repair, s.Queue); !errors.Is(err, ErrNoRepair) {
		t.Fatalf("stale launch: %v", err)
	}
	if a.atRemote("refs/heads/"+protocol.FixBranch("main")) != "" {
		t.Fatal("stale dispatch used its budget")
	}
}
