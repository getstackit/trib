package engine

import (
	"flag"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/getstackit/trib/internal/protocol"
)

var landingCases = flag.String("sim.landing", "", "Landing counterexamples from script/formal")
var landingPushHooks sync.Map // watcher clone -> func([]string) before Git receives a push

func TestLandingCounterexamples(t *testing.T) {
	runCounterexamples(t, *landingCases, protocolCase.replayLanding)
}

// A breaks the build by itself. B and the unrelated advance X both
// fix it. Both requests for A refer to exactly the same commit.
func (s protocolCase) replayLanding(t *testing.T) {
	a, b := twoMachines(t)
	a.write("trib.yaml", "checks:\n  good: test ! -e A || test -e B || test -e X\nstages:\n  - name: fast\n    checks: [good]\n")
	a.recordStaged("use Landing.Pass")
	a.git("push", "-q", "origin", "main")
	ctx := t.Context()
	l := lander{Trib: b.Trib, branch: "main"}
	var base, name string
	var m, delayed marker
	var current RequestID
	var scan queueScan
	var ready *preparedLanding
	var replaced, decided bool
	submit := func() {
		t.Helper()
		id, err := a.publishRequest(ctx, "main", m)
		if err != nil || id == "" || id == current || a.atRemote(name) != string(id) {
			t.Fatalf("publishing %s: %s, %v", m.title, id, err)
		}
		current = id
	}
	replace := func() {
		// The old watcher has already read the remote branch and built
		// its deletion. Publish a fresh request just before the push.
		landingPushHooks.Store(b.repo.Dir, func(args []string) {
			if slices.Contains(args, ":"+name) {
				landingPushHooks.Delete(b.repo.Dir)
				submit()
				replaced = true
			}
		})
		t.Cleanup(func() { landingPushHooks.Delete(b.repo.Dir) })
	}
	for i, action := range s.Actions {
		t.Logf("%d %s", i+1, action)
		switch action {
		case "SubmitPair":
			a.work("A", "A", "work")
			name = protocol.RequestPrefix("main") + "A"
			m = marker{name: "A", branch: "A", head: a.git("rev-parse", "HEAD"), title: "first"}
			other := a.again()
			other.work("B", "B", "work")
			delayed = m
			delayed.title = "second"
			delayed.after = other.git("rev-parse", "HEAD") + " B"
			submit()
			other.handOver()
		case "LandPair":
			if _, _, err := b.sync(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			base = a.remoteMain()
			pair, err := b.repo.scan("main", base)
			if err != nil || len(pair.requests) != 2 {
				t.Fatalf("expected both requests: %v, %v", pair.requests, err)
			}
			plan, err := l.planLanding(pendingWork(base, pair.requests), &attempt{head: base})
			if err != nil || plan == nil {
				t.Fatalf("planning pair: %v", err)
			}
			checked, err := l.prepareLanding(ctx, plan)
			if err != nil || checked == nil {
				t.Fatalf("checking pair: %v", err)
			}
			landed, err := checked.apply(ctx)
			if err != nil || len(landed) != 2 || a.atRemote(name) != "" || a.remoteMain() != landed[1] {
				t.Fatalf("landing pair: %v, %v", landed, err)
			}
			base = landed[1]
		case "ResubmitAndScan":
			// The empty marker lease matches again, even though A landed.
			m = delayed
			submit()
			if _, _, err := b.sync(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			fresh, err := b.repo.scan("main", base)
			if err != nil || len(fresh.requests) != 0 || len(fresh.stale) != 1 || fresh.stale[0].id != current {
				t.Fatalf("already landed work: %+v, %v", fresh, err)
			}
			l.cleanRequests(ctx, fresh.stale)
			if a.atRemote(name) != "" || a.remoteMain() != base {
				t.Fatal("expected only the duplicate marker to be removed")
			}
			return
		case "PrepareOrdered":
			a.work("B", "B", "work")
			tip := a.git("rev-parse", "HEAD")
			a.git("push", "-q", "origin", "B")
			a.work("A", "A", "work")
			name = protocol.RequestPrefix("main") + "A"
			m = marker{name: "A", branch: "A", head: a.git("rev-parse", "HEAD"), title: "ordered", after: tip + " B"}
		case "Hold":
			b.git("fetch", "-q", "origin", "refs/heads/B:"+protocol.Branches+"B")
			u, err := b.repo.indexTips("main", base, scan)
			if err != nil {
				t.Fatal(err)
			}
			if err = l.holdBack(u, base, scan.requests); err != nil || len(scan.requests) != 1 || !l.report.blocked(scan.requests[0]) {
				t.Fatalf("selected too soon: %v %+v", err, l.report.Behind)
			}
			decided = true
		case "PrepareA", "PrepareB":
			branch := action[len("Prepare"):]
			a.work(branch, branch, "work")
			name = protocol.RequestPrefix("main") + branch
			m = marker{name: branch, branch: branch, head: a.git("rev-parse", "HEAD"), title: "first"}
		case "PrepareAgain":
			if _, _, err := a.sync(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			m.title = "replacement"
		case "SubmitA", "SubmitB":
			submit()
		case "Rewrite":
			a.git("push", "-q", "origin", ":refs/heads/A")
		case "External":
			a.git("switch", "-q", "main")
			a.pushAll("X")
		case "ReadMain":
			base = a.remoteMain()
			b.git("fetch", "-q", "origin", "+refs/heads/main:"+protocol.Branches+"main")
		case "ReadBranches":
			if a.atRemote("refs/heads/"+m.branch) != "" {
				b.git("fetch", "-q", "origin", "+refs/heads/"+m.branch+":"+protocol.Branches+m.branch)
			}
		case "ReadMarkers":
			b.git("fetch", "-q", "origin", "+"+name+":"+name)
			var err error
			scan, err = b.repo.scan("main", base)
			if err != nil {
				t.Fatal(err)
			}
		case "Clean", "ReplaceDuringClean":
			if len(scan.stale) != 1 || scan.stale[0].id != current {
				t.Fatalf("expected a stale marker: %+v", scan.stale)
			}
			if action == "ReplaceDuringClean" {
				replace()
			}
			l.cleanRequests(ctx, scan.stale)
			decided = true
		case "Check":
			if len(scan.requests) != 1 || scan.requests[0].id() != current {
				t.Fatalf("expected a pending request: %+v", scan.requests)
			}
			result := &attempt{head: base}
			batch, err := l.planLanding(pendingWork(base, scan.requests), result)
			if err != nil || batch == nil {
				t.Fatalf("planning: %v", err)
			}
			ready, err = l.prepareLanding(ctx, batch)
			if err != nil {
				t.Fatal(err)
			}
			if s.Fault == "unchecked" {
				if ready != nil || len(result.failed) == 0 {
					t.Fatal("the broken tree was not rejected by checks")
				}
			} else if ready == nil {
				t.Fatal("expected a checked landing")
			}
		case "Publish", "ReplaceDuringPublish":
			if action == "ReplaceDuringPublish" {
				replace()
			}
			if ready != nil {
				commits, err := ready.apply(ctx)
				// A moved main is recoverable. A marker lease rejection
				// leaves main unchanged, so recoverPush returns the Git error.
				if len(commits) != 0 || (err != nil && (!replaced || !strings.Contains(err.Error(), "stale info"))) {
					t.Fatalf("stale publication: %v, %v", commits, err)
				}
			}
			decided = true
		default:
			t.Fatalf("unsupported Landing action %q", action)
		}
	}
	if !decided || current == "" || replaced != (s.Fault == "cleanup" || s.Fault == "marker") {
		t.Fatalf("missing decision or race: %v", s.Actions)
	}
	if s.Fault == "base" && base == a.remoteMain() {
		t.Fatal("main never advanced")
	}
	if a.atRemote(name) != string(current) || a.remoteMain() != a.git("rev-parse", "main") {
		t.Fatal("lost a request or overwrote main")
	}
	if _, _, err := b.sync(ctx, "main"); err != nil {
		t.Fatal(err)
	}
	fresh, err := b.repo.scan(l.branch, a.remoteMain())
	if err != nil || len(fresh.requests) != 1 || fresh.requests[0].id() != current {
		t.Fatalf("request %s no longer pending: %+v, %v", current, fresh.requests, err)
	}
}
