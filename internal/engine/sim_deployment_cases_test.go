package engine

import (
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var deploymentCases = flag.String("sim.deployment", "", "Deployment counterexamples from script/formal")

func TestDeploymentCounterexamples(t *testing.T) {
	runCounterexamples(t, *deploymentCases, protocolCase.replayDeployment)
}

func (s protocolCase) replayDeployment(t *testing.T) {
	if len(s.Actions) == 0 {
		t.Fatal("missing fast history")
	}
	a, b, site, prod, first := withDeploys(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	b.earlyRun("fast", "staging", "production")
	if s.Fault == "deploying" {
		a.write("trib.yaml", strings.Replace(a.git("show", "HEAD:trib.yaml"), "    checks: [up]", "    checks: [up]\n    deploy: test", 1)+"\n")
	}
	middle := a.pushed("middle")
	if s.Actions[0] == "PassAll" {
		b.earlyRun("fast")
	} else if s.Actions[0] != "SkipMiddle" {
		t.Fatal("unknown fast history")
	}
	latest := a.pushed("latest")
	b.earlyRun("fast")
	config, err := b.repo.config(latest)
	must(err)
	stage, err := config.Stage("staging")
	must(err)
	production, err := config.Stage("production")
	must(err)
	// Read both refs from a different clone after every verification.
	history := func(tag string, rollback bool) {
		t.Helper()
		must(a.repo.fetch(ctx, "main"))
		passes, err := a.repo.stagePasses(stage)
		must(err)
		if passes.latest != tag || !passes.verified(first) || passes.verified(middle) != rollback || passes.verified(latest) != (tag == latest) {
			t.Fatalf("unexpected staging history: %+v", passes)
		}
	}
	history(first, false)
	b.live = &reporter{wake: make(chan struct{}, 1)}
	defer b.searches.wg.Wait()
	var pending *plan
	var request string
	var verified bool
	for i, action := range s.Actions[1:] {
		t.Logf("%d %s", i+1, action)
		switch action {
		case "StartDeploy":
			_, err := a.ask(ctx, stage.Name, Ask{Commit: latest, From: first, Time: time.Now()})
			must(err)
			must(b.repo.fetch(ctx, "main"))
			b.events = asWatch(b, time.Hour)
			b.deploying("deploying")
			p := promoter{Trib: b.Trib, branch: "main"}
			must(p.advance(ctx, config, latest, stage))
		case "Site0", "Site1", "Site2":
			site.running.Store([]string{first, middle, latest}[action[4]-'0'])
		case "Begin":
			pending, _, err = b.next(ctx, "main", "staging")
			must(err)
			if s.Fault == "deploying" {
				if pending.pending != 0 || !strings.Contains(pending.waiting, "deploying") || a.shared("env/staging") != latest {
					t.Fatalf("expected to wait for distribution: %+v", pending)
				}
				history(first, false)
				verified = true
				continue
			}
			if s.Fault == "early" {
				if !strings.Contains(pending.waiting, "no recorded pass for fast") || a.shared("env/staging") != middle {
					t.Fatalf("expected to wait on the skipped commit: %+v", pending)
				}
				continue
			}
			if pending.waiting != "" || pending.pending == 0 || pending.target != site.running.Load() {
				t.Fatalf("expected an eligible deployment: %+v", pending)
			}
		case "Verify", "VerifyThenRollBack":
			if pending == nil {
				t.Fatal("no verification in progress")
			}
			if pending.waiting != "" {
				history(first, false)
				verified = s.Fault == "early"
				pending = nil
				continue
			}
			if action == "VerifyThenRollBack" {
				// Sample the latest commit for stillRunning, then roll the site
				// back before the verifier can append to the pass history.
				confirm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					fmt.Fprintln(w, site.running.Swap(middle))
				}))
				t.Cleanup(confirm.Close)
				pending.stage.Environment = confirm.URL
			}
			must(b.verify(ctx, "main", pending, true))
			if s.Fault == "moved" {
				history(first, false)
				verified = pending.target == latest && site.running.Load() == first && strings.Contains(b.out.String(), "changed during the checks")
			} else {
				history(latest, pending.target == middle)
				verified = s.Fault == "archive" || s.Fault == "back" && pending.target == middle
			}
			pending = nil
		case "AskMiddle", "AskLatest":
			target := middle
			if action == "AskLatest" {
				target = latest
			}
			request, err = a.ask(ctx, "production", Ask{Commit: target, From: a.shared("env/production"), Time: time.Now()})
			must(err)
		case "ProductionLatest":
			prod.running.Store(latest)
			must(b.observe(ctx, latest, production, true))
		case "Consider":
			must(b.repo.fetch(ctx, "main"))
			p := promoter{Trib: b.Trib, branch: "main"}
			id, asked, err := p.asked("production")
			must(err)
			if id == "" || id != request || asked.From != first {
				t.Fatal("lost the original promotion request")
			}
			must(p.consider(ctx, config, latest, production, &PromotionReport{}, id, asked))
			must(a.repo.fetch(ctx, "main"))
			saved, err := a.repo.promotions("production")
			must(err)
			decision := saved.answer(id)
			why := map[string]string{"skipped": "no recorded pass for staging", "from": "isn't what it ran"}[s.Fault]
			if decision.State != PromotionStateRefused || why == "" || !strings.Contains(decision.Why, why) {
				t.Fatalf("unexpected promotion decision: %+v", decision)
			}
			verified = true
		default:
			t.Fatalf("unsupported Deployment action %q", action)
		}
	}
	if !verified {
		t.Fatalf("did not verify %s with %v", s.Fault, s.Actions)
	}
}
