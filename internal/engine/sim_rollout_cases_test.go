package engine

import (
	"context"
	"flag"
	"strings"
	"testing"
	"time"
)

var rolloutCases = flag.String("sim.rollout", "", "Rollout counterexamples from script/formal")

func TestRolloutCounterexamples(t *testing.T) {
	runCounterexamples(t, *rolloutCases, protocolCase.replayRollout)
}

// Start at Rollout.Init with a single accepted promotion. The live host
// keeps running the predecessor throughout the fast counterexamples.
func (s protocolCase) replayRollout(t *testing.T) {
	a, b, prod, candidate := rolling(t, "[release, verify]\n    automatic: true", "  release: echo release >>LOG\n  verify: echo verify >>LOG\n")
	ctx := t.Context()
	old := a.git("rev-parse", candidate+"^")
	prod.running.Store(old)
	b.earlyRun("fast", "staging", "production")
	a.asks(old, candidate)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(b.repo.fetch(ctx, "main"))
	config, err := b.repo.config(candidate)
	must(err)
	stage, err := config.Stage("production")
	must(err)
	b.events = asWatch(b, time.Hour)
	p := &promoter{Trib: b.Trib, branch: "main"}
	id, ask, err := p.asked(stage.Name)
	must(err)
	if id == "" {
		t.Fatal("no request")
	}
	initial := Promotion{Ask: ask, ID: id, Plan: candidate, State: PromotionStateDeploying, Accepted: time.Now().UTC()}
	must(p.report(ctx, stage, &PromotionReport{Past: []Promotion{initial}}))
	report := func() PromotionReport {
		t.Helper()
		// Check what another clone can fetch, including after a rejected write.
		must(a.repo.fetch(ctx, "main"))
		rep, err := a.repo.promotions(stage.Name)
		must(err)
		return rep
	}
	var stale PromotionReport
	var observed Promotion
	var second *promoter
	var verified bool
	head := candidate
	for i, action := range s.Actions {
		t.Logf("%d %s", i+1, action)
		switch action {
		case "ChangePlan":
			text := a.git("show", "HEAD:trib.yaml")
			a.write("trib.yaml", strings.Replace(text, "echo release", "echo changed", 1)+"\n")
			a.recordStaged("change the current release command")
			a.git("push", "-q", "origin", "main")
			head = a.remoteMain()
		case "Read1":
			must(b.repo.fetch(ctx, "main"))
			config, err = b.repo.config(head)
			must(err)
		case "Read2":
			// Snapshot the other watcher's refs before either one starts.
			c := b.again()
			c.events = asWatch(c, 0)
			second = &promoter{Trib: c.Trib, branch: "main"}
		case "Start1", "Start2":
			actor := p
			if action == "Start2" {
				actor = second
			}
			if actor == nil {
				t.Fatal("start without watcher")
			}
			err := actor.advance(ctx, config, head, stage)
			actor.steps.wg.Wait()
			if a.stepped() != "release\n" {
				t.Fatalf("step log: %q", a.stepped())
			}
			if actor == second {
				if err == nil || actor.steps.by[stage.Name] != nil {
					t.Fatal("both watchers claimed the release")
				}
				verified = s.Fault == "identical"
			} else {
				must(err)
				verified = s.Fault == "skip" || s.Fault == "head" && head != candidate
			}
			claim := report().answer(id).Rollout
			proc := p.steps.by[stage.Name]
			if claim == nil || claim.Done != 0 || claim.Running != "release" || proc == nil || claim.Attempt == "" || claim.Attempt != proc.attempt {
				t.Fatal("step does not match the published claim")
			}
		case "NextStep":
			must(p.advance(ctx, config, head, stage))
			p.steps.wg.Wait()
			claim := report().answer(id).Rollout
			if claim == nil || claim.Done != 1 || claim.Running != "verify" || a.stepped() != "release\nverify\n" {
				t.Fatalf("out of order release: %+v, log %q", claim, a.stepped())
			}
		case "Timeout", "Finish":
			if action == "Timeout" {
				// An external effect occurred, but the worker lost its result.
				p.steps.by[stage.Name].end(nil, &unknownStep{context.DeadlineExceeded})
			}
			must(p.advance(ctx, config, head, stage))
			if action == "Timeout" && !report().needsReview() {
				t.Fatal("uncertain outcome lost")
			}
		case "ReadResult":
			stale = report()
			observed = stale.answer(id)
			if observed.State != PromotionStateDeploying || observed.Rollout == nil || observed.Rollout.Done != 2 {
				t.Fatalf("waiting for confirmation: %+v", observed)
			}
		case "ObserveOld":
			// Move past the confirmation deadline without sleeping.
			past := time.Now().Add(-deployLimit - time.Second)
			observed.Rollout.Began = &past
			must(p.confirm(ctx, head, stage, &observed))
			if !observed.Uncertain || observed.State != PromotionStateFailed || !strings.Contains(observed.Why, short(old)) {
				t.Fatalf("confirmation with old host: %+v", observed)
			}
		case "Refuse", "Automatic":
			next := Ask{Commit: candidate, From: old, Time: time.Now(), Automatic: action == "Automatic"}
			if !next.Automatic {
				next.From = candidate // stale From
			} else {
				why, err := p.refuse(config, head, stage, next)
				must(err)
				if why != "" {
					t.Fatalf("retry already ineligible: %s", why)
				}
			}
			request, err := a.ask(ctx, stage.Name, next)
			must(err)
			rep := report()
			must(p.consider(ctx, config, head, stage, &rep, request, next))
			saved := report()
			if saved.answer(request).State != PromotionStateRefused {
				t.Fatal("request not refused")
			}
			if next.Automatic {
				if !saved.needsReview() {
					t.Fatal("retry cleared the hold")
				}
				verified = s.Fault == "repeat"
			} else {
				if current := saved.active(); current == nil || current.ID != id {
					t.Fatal("refusal hid the active release")
				}
				verified = s.Fault == "refusal"
			}
		case "Publish":
			err := p.keep(ctx, stage, &stale, observed)
			saved := report()
			if s.Fault == "lease" {
				if err == nil || saved.Past[0].State != PromotionStateRefused || saved.active() == nil {
					t.Fatal("stale publication replaced the refusal")
				}
			} else {
				must(err)
				if !saved.needsReview() {
					t.Fatal("lost the unconfirmed release")
				}
			}
			verified = s.Fault == "lease" || s.Fault == "adapter"
		default:
			t.Fatalf("unsupported Rollout action %q", action)
		}
	}
	if !verified {
		t.Fatalf("did not exercise %s with %v", s.Fault, s.Actions)
	}
}
