package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

func TestAnAutomaticStageNeedsNobody(t *testing.T) {
	a, b, staging, production, first := withDeploys(t)
	// An automatic request names the commit it replaces. Let the watcher
	// observe that commit before enabling automatic deployment.
	stop := b.watch()
	eventually(t, "staging reports the first commit", func() bool { return a.shared("env/staging") == first })
	stop()
	config := a.git("show", "HEAD:trib.yaml")
	a.write("trib.yaml", strings.Replace(config, "    checks: [up]\n", "    checks: [up]\n    deploy: test\n    automatic: true\n", 1)+"\n")
	a.git("commit", "-q", "-m", "deploy staging too")
	a.git("push", "-q", "origin", "main")
	next := a.git("rev-parse", "main")
	before := production.running.Load()
	b.deploying(adapter.Deploying)
	stop = b.watch()
	defer stop()
	eventually(t, "trib asks for it by itself", func() bool {
		past := a.stage("staging").Environment.Promotions
		return len(past) == 1 && past[0].Commit == next && past[0].From == first && past[0].Automatic && past[0].State == PromotionStateDeploying
	})
	staging.running.Store(next)
	b.deploying(adapter.Deployed)
	eventually(t, "it passes there", func() bool { return a.shared("confidence/staging") == next })
	// The confidence tag and the promotion report are published separately.
	eventually(t, "the automatic promotion finishes", func() bool {
		e := a.stage("staging").Environment
		return e.Automatic && len(e.Promotions) == 1 && e.Promotions[0].Commit == next && e.Promotions[0].State == PromotionStateDone
	})
	if e := a.stage("production").Environment; len(e.Promotions) > 0 || e.Automatic || production.running.Load() != before {
		t.Errorf("it touched production: %+v", e)
	}
}

func TestWhenTribDoesntAskAgain(t *testing.T) {
	now := time.Now()
	at := func(ago time.Duration) *time.Time { then := now.Add(-ago); return &then }
	by := func(automatic bool, commit string, state PromotionState, ended *time.Time) Promotion {
		return Promotion{Commit: commit, From: "old", Automatic: automatic, State: state, Ended: ended}
	}
	failed := by(true, "new", PromotionStateFailed, at(time.Hour))
	for name, c := range map[string]struct {
		past []Promotion
		want bool
	}{
		"nothing yet":         {nil, false},
		"another commit":      {[]Promotion{by(false, "old", PromotionStateDone, at(0))}, false},
		"it is there":         {[]Promotion{by(true, "new", PromotionStateDone, at(0))}, true},
		"a person went back":  {[]Promotion{by(false, "old", PromotionStateDone, at(0)), by(true, "new", PromotionStateDone, at(0))}, true},
		"one failed just now": {[]Promotion{by(true, "new", PromotionStateFailed, at(time.Second))}, true},
		"one failed":          {[]Promotion{failed}, false},
		"three failed":        {[]Promotion{failed, failed, failed}, true},
		"refused":             {[]Promotion{by(true, "new", PromotionStateRefused, at(time.Hour))}, true},
	} {
		if got := (PromotionReport{Past: c.past}).settled("new", "old", now); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	moved := PromotionReport{Past: []Promotion{by(true, "new", PromotionStateRefused, at(0))}}
	if moved.settled("new", "other", now) {
		t.Error("it gives up because something else ran there for a moment")
	}
}

func TestAutomaticDeploymentWaitsForReview(t *testing.T) {
	a, b, prod, candidate := rolling(t, "release\n    automatic: true", "  release: echo release >>LOG\n")
	old := a.git("rev-parse", candidate+"^")
	prod.running.Store(old)
	b.earlyRun("fast", "staging", "production")
	b.events = newRecorder(b.repo, "main")
	p := promoter{Trib: b.Trib, branch: "main"}
	round := func() PromotionReport {
		t.Helper()
		if err := p.round(t.Context(), 0); err != nil {
			t.Fatal(err)
		}
		p.steps.wg.Wait()
		rep, err := b.repo.promotions("production")
		if err != nil || len(rep.Past) == 0 {
			t.Fatalf("missing promotion: %v, output %s", err, b.out)
		}
		return rep
	}
	rep := round()
	if a.stepped() != "release\n" || !rep.Past[0].Automatic {
		t.Fatalf("original: %q %+v", a.stepped(), rep.Past)
	}
	// Replace the watcher between the external effect and recording the result.
	p = promoter{Trib: b.Trib, branch: "main"}
	rep = round()
	if rep.Past[0].State != PromotionStateFailed {
		t.Fatalf("restart: %+v", rep.Past)
	}
	if !rep.needsReview() {
		t.Fatal("interrupted release would be retried")
	}
	// Advance past the automatic retry delay.
	past := time.Now().Add(-automaticWait - time.Second)
	rep.Past[0].Ended = &past
	if err := p.report(t.Context(), Stage{Name: "production"}, &rep); err != nil {
		t.Fatal(err)
	}
	rep = round()

	if len(rep.Past) != 1 || a.stepped() != "release\n" {
		t.Error("repeated a step whose outcome was unknown")
	}

	// A refused request leaves the hold in place. A deliberate promotion
	// after inspection is allowed to make a new attempt.
	if _, err := a.ask(t.Context(), "production", Ask{From: old, Commit: candidate, Automatic: true, Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if rep = round(); !rep.needsReview() || rep.Past[0].State != PromotionStateRefused {
		t.Fatalf("unexpected retry: %+v", rep.Past)
	}
	a.asks(old, candidate)
	if rep = round(); rep.needsReview() || rep.Past[0].Automatic || a.stepped() != "release\nrelease\n" {
		t.Fatalf("manual promotion: %+v", rep.Past)
	}
}
