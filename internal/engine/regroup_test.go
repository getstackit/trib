package engine

import (
	"strings"
	"testing"
	"time"
)

// Replacing the API request changes the merge but leaves the web inputs alone.
func TestRebuildBatchAfterAbandoningGroup(t *testing.T) {
	for _, prediction := range []bool{false, true} {
		t.Run(map[bool]string{false: "interrupted", true: "prediction"}[prediction], func(t *testing.T) {
			a, b, g, work := grouping(t, parts, "api/old", "web/kept", "api/new")
			a.ran() // verification of main
			head := b.git("rev-parse", "origin/main")
			g.ctx, g.stage, g.done = t.Context(), "fast", make(bell, 1)
			g.events = newRecorder(b.repo, "main")
			defer g.drop()
			m, _, err := g.fill(merging{lander: g.lander, head: head}, work[:1])
			if err != nil {
				t.Fatal(err)
			}
			if prediction {
				base := m.merges.tree()
				m, _, err = g.fill(merging{lander: g.lander, head: m.merges.tip(), on: m.merges.requests()}, work[1:2])
				if err != nil {
					t.Fatal(err)
				}
				on := &aheadOf{tips: []string{work[0].SHA}, base: base, turn: make(chan struct{})}
				if err := g.beginOn(on, m, nil, g.newRun("", head), nil); err != nil {
					t.Fatal(err)
				}
				<-g.running[0].done
				if err := g.settle(head, work[1:]); err != nil || len(g.running) != 0 {
					t.Fatalf("settle: %v", err)
				}
				if got := a.ran(); got != "api web" {
					t.Fatalf("predicted: %s", got)
				}
			} else {
				backend := g.backend
				g.backend = interruptedBackend{backend, make(chan struct{}), func() {}}
				if err := m.add(work[1]); err != nil {
					t.Fatal(err)
				}
				if err := g.start(m); err != nil {
					t.Fatal(err)
				}
				eventually(t, "web passed", func() bool { return g.checkpoint() != nil })
				g.drop()
				g.backend = backend
				if got := a.ran(); got != "web" {
					t.Fatalf("interrupted: %s", got)
				}
			}
			if prediction {
				// The rebuilt merge can itself run as a group before landing.
				next, _, err := g.fill(merging{lander: g.lander, head: head}, work[1:])
				if err != nil {
					t.Fatal(err)
				}
				if err := g.begin(next, nil, g.newRun("", head)); err != nil {
					t.Fatal(err)
				}
				<-g.running[0].done
				if err := g.takeAnswers(head, work[1:]); err != nil || len(g.ready) != 2 {
					t.Fatalf("rebuilt group: %v, ready %v", err, g.ready)
				}
			}
			got, err := g.land(t.Context(), head, work[1:])
			if err != nil || !got.landed() || len(got.commits()) != 2 {
				t.Fatalf("land: %+v, %v", got, err)
			}
			if ran := a.ran(); ran != "api" {
				t.Fatalf("reran %q, want only api: %s", ran, b.out)
			}
			if files := a.remote("ls-tree", "-r", "--name-only", "main"); strings.Contains(files, "api/old") || !strings.Contains(files, "api/new") || !strings.Contains(files, "web/kept") {
				t.Fatal(files)
			}
			msg := b.git("show", "-s", "--format=%B", got.commits()[1])
			if !strings.Contains(msg, "web passed") || !strings.Contains(msg, "api passed") {
				t.Fatal(msg)
			}
		})
	}
}

func TestDiscardedPassRequiresCurrentPolicy(t *testing.T) {
	f := newFixture(t)
	f.decide()
	c := plannedCheck{name: "web", kind: "fast", key: "first", Run: "web"}
	p := groupPass{at: time.Now(), stage: c.kind, key: c.key, asks: c.Asks(), pass: pastPass{on: thisPlatform, took: time.Second}}
	for _, reason := range []string{"clean", "hotfix", "failed", "wrong key", "platform", "expired", "retry", "stage", "files", "limit", "disproved", "compatible"} {
		t.Run(reason, func(t *testing.T) {
			c, p := c, p
			l := &lander{Trib: newTrib(f.repo, f.backend, f.out)}
			switch reason {
			case "clean":
				l.clean = true
			case "hotfix":
				l.hotfix = "production"
			case "failed":
				l.history.recordFailure(c, "failed")
			case "wrong key":
				c.key = "other"
			case "platform":
				p.pass.on = elsewhere
			case "expired":
				p.at = p.at.Add(-time.Hour)
			case "retry":
				c.second = true
			case "stage":
				c.kind = "other"
			case "files":
				c.Files = []string{"other"}
			case "limit":
				c.Limit = time.Minute
			case "disproved":
				l.live = &reporter{stage: "fast", report: Report{Disproved: []Disproof{{Check: c.name, Key: c.key}}}}
			case "compatible":
				p.pass.on = elsewhere
				c.Anywhere = true
			}
			l.regrouped = map[string]groupPass{c.name: p}
			l.reuseGroupPasses([]plannedCheck{c})
			if _, ok := l.history.passed[c.key]; ok != (reason == "compatible") {
				t.Fatalf("history: %v", l.history.passed)
			}
		})
	}
}
