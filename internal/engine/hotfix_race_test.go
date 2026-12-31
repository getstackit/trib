package engine

import (
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

var hotfixCases = flag.String("sim.hotfix", "", "Hotfix counterexamples from script/formal")

func TestHotfixCounterexamples(t *testing.T) {
	runCounterexamples(t, *hotfixCases, protocolCase.replayHotfix)
}

// Each of these lost a hotfix that trib had said landed: production moved on without it,
// which took its branch away, and nothing had it in line any more.
func TestHotfixAndPromotionAtTheSameTime(t *testing.T) {
	for _, s := range []protocolCase{
		{"claim", strings.Fields("Check Ask Consider Answer Land")},
		{"silent", strings.Fields("Check Ask Consider Land Answer")},
		{"late", strings.Fields("Ask Consider Answer Deploy Finish Check Land")},
	} {
		t.Run(s.Fault, func(t *testing.T) { s.replayHotfix(t) })
	}
}

// heldTask is a round of a task that stops just before it pushes a ref.
type heldTask struct{ release, done chan struct{} }

func hold(t *testing.T, f *fixture, ref string, round func() error) *heldTask {
	t.Helper()
	h := &heldTask{make(chan struct{}), make(chan struct{})}
	reached := make(chan struct{})
	landingPushHooks.Store(f.repo.Dir, func(args []string) {
		if slices.ContainsFunc(args, func(arg string) bool { return strings.HasSuffix(arg, ":"+ref) }) {
			landingPushHooks.Delete(f.repo.Dir)
			close(reached)
			<-h.release
		}
	})
	go func() {
		defer close(h.done)
		if err := round(); err != nil {
			t.Logf("rejected: %v", err)
		}
	}()
	select {
	case <-reached:
	case <-h.done:
		t.Fatalf("it never pushed %s", ref)
	}
	return h
}

func (h *heldTask) finish() { close(h.release); <-h.done }

// Production runs the first commit, main's second one is ready for it, and a hotfix is in
// line. The hotfixer and the promoter are tasks of one watcher. Each has a clone, so that
// it can be interrupted with an older view of the remote.
func (s protocolCase) replayHotfix(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, b, staging, production, first := withDeploys(t)
	b.earlyRun("fast", "staging", "production")
	second := a.pushed("other")
	staging.running.Store(second)
	must(b.repo.fetch(ctx, "main"))
	b.earlyRun("fast", "staging")
	a.hotfix("fix/one", "mended", "x")
	fix, target := a.git("rev-parse", "HEAD"), hotfixBranch("production")
	_, err := a.submit(ctx, a.repo.submissionState(target), submission{Head: git.CommitID(fix), Base: git.Revision(first), Branch: "fix/one"})
	must(err)
	marker := protocol.RequestPrefix(target) + "fix/one"
	request := a.atRemote(marker)
	c := b.again()
	c.deploying("deploying")
	b.events, c.events = asWatch(b, 0), asWatch(c, 0)
	c.events.log.writer = b.events.log.writer
	h := &hotfixer{Trib: b.Trib, branch: "main", by: map[string]*stageHotfixes{}, unhurried: b.backend}
	p := &promoter{Trib: c.Trib, branch: "main"}
	land := func() error { _, err := h.round(ctx); return err }
	promote := func() error { return p.round(ctx, 0) }
	t.Cleanup(func() {
		landingPushHooks.Delete(b.repo.Dir)
		landingPushHooks.Delete(c.repo.Dir)
		for _, stage := range h.by {
			stage.wg.Wait()
		}
	})
	last := func() Promotion {
		t.Helper()
		must(a.repo.fetch(ctx, "main"))
		return a.promoted()
	}

	var landing, answering *heldTask
	accepted, landed := false, false
	for i, action := range s.Actions {
		t.Logf("%d %s", i+1, action)
		switch action {
		case "Check":
			landing = hold(t, b, "refs/heads/"+target, land)
		case "Land":
			landing.finish()
			landed = a.hotfixTip() != ""
			if (a.atRemote(marker) == "") != landed || !landed && a.atRemote(marker) != request {
				t.Fatalf("the hotfix is on its branch: %t, and in line: %q", landed, a.atRemote(marker))
			}
			if want := !accepted || last().Ended != nil; landed != want {
				t.Fatalf("landed = %t with %s", landed, last())
			}
		case "Ask":
			a.asks(first, second)
		case "Consider":
			answering = hold(t, c, protocol.Done+"production", promote)
		case "Answer":
			answering.finish()
			accepted = last().Commit == second && last().State == PromotionStateDeploying
			if accepted == landed {
				t.Fatalf("accepted = %t and landed = %t: %s", accepted, landed, last())
			}
		case "Deploy":
			production.running.Store(second)
			c.deploying("deployed")
		case "Finish":
			must(promote())
			if last().State != PromotionStateDone || a.shared("env/production") != second {
				t.Fatalf("%s, and the tag is at %s", last(), short(a.shared("env/production")))
			}
		default:
			t.Fatalf("unsupported Hotfix action %q", action)
		}
	}

	// Whichever was second has another go. The hotfix ends up on top of what production runs.
	runs := first
	if accepted {
		runs = second
		production.running.Store(second)
		c.deploying("deployed")
	}
	must(promote())
	must(land())
	must(land())
	if now := last(); !accepted && (now.State != PromotionStateRefused || !strings.Contains(now.Why, "it lacks the hotfix")) {
		t.Errorf("without the hotfix: %s", now)
	}
	tip := a.hotfixTip()
	if tip == "" || a.atRemote(marker) != "" {
		t.Fatalf("lost the hotfix: branch %q, request %q", tip, a.atRemote(marker))
	}
	for _, commit := range []string{runs, fix} {
		if on, err := a.repo.contains(tip, commit); err != nil || !on {
			t.Errorf("the hotfix branch lacks %s (%v)", short(commit), err)
		}
	}
}
