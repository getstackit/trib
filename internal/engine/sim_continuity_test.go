package engine

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

var continuityCases = flag.String("sim.continuity", "", "Continuity counterexamples from script/formal")
var continuityTrace = flag.String("sim.continuityTrace", "", "record recovery from fresh clones")

type continuityRow struct {
	Action, Queue, Phase string
	Marker, Restored     bool
	Effects              int
}

func TestContinuityCounterexamples(t *testing.T) {
	runCounterexamples(t, *continuityCases, func(c protocolCase, t *testing.T) {
		replayContinuity(t, c.Actions)
	})
}

// Interrupt each durable boundary in turn. Also lose a worker just before
// its effect and interrupt recovery itself after the replacement claims.
func TestContinuityTrace(t *testing.T) {
	normal := strings.Fields("Repair Launch Land Collect Confirm")
	var cases [][]string
	for i := 0; i <= len(normal); i++ {
		actions := append(slices.Clone(normal[:i]), "Crash", "Compact", "Restart")
		actions = append(actions, normal[i:]...)
		if i == 2 || i == 3 {
			actions = actions[:len(actions)-1] // unknown outcome needs a human
		}
		cases = append(cases, actions)
	}
	cases = append(cases, strings.Fields("ArmCrash Restart Repair Compact Crash Restart Collect Land"))
	traces := make([][]continuityRow, len(cases))
	t.Run("boundaries", func(t *testing.T) {
		for i, actions := range cases {
			t.Run(strings.Join(actions, "-"), func(t *testing.T) {
				traces[i] = replayContinuity(t, actions)
			})
		}
	})
	if *continuityTrace != "" {
		t.Run("process death", TestProcessRecovery)
		data, err := json.Marshal(traces)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(*continuityTrace, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// Discard all watcher state including the local refs, object cache and
// step handles. Only the remote, the live host and its effect log remain.
func restartFromGit(t *testing.T, remote string) *Trib {
	t.Helper()
	repo := Repo{Dir: t.TempDir()}
	forgetAfterTest(t, repo.Dir)
	if _, err := repo.run("clone", "-q", "--no-local", "--branch", "main", remote, "."); err != nil {
		t.Fatal(err)
	}
	w := newTrib(repo, fixtureLocal(repo), &bytes.Buffer{})
	t.Cleanup(w.environments.wg.Wait)
	w.events = newRecorder(repo, "main")
	w.events.log.writer = newWriter()
	return w
}

func replayContinuity(t *testing.T, actions []string) []continuityRow {
	a, b, prod, candidate := rolling(t, "release", "  release: if test ! -f LOG.stop; then echo $TRIB_PROMOTION >>LOG; fi\n")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	remote := a.git("remote", "get-url", "origin")
	old := a.git("rev-parse", candidate+"^")
	prod.running.Store(old)
	b.earlyRun("fast", "staging", "production")
	a.asks(old, candidate)
	client := a.again()
	client.work("pending", "waiting", "work")
	client.handOver()
	a.push("broken")
	broken := a.remoteMain()
	ref := protocol.RequestPrefix("main") + "pending"
	marker := a.atRemote(ref)
	if marker == "" {
		t.Fatal("missing initial request")
	}
	b.events = asWatch(b, time.Hour)
	l := &lander{Trib: b.Trib, branch: "main", stage: "fast"}
	p := &promoter{Trib: b.Trib, branch: "main"}
	must(b.repo.fetch(ctx, "main"))
	config, err := b.repo.config(candidate)
	must(err)
	stage, err := config.Stage("production")
	must(err)
	id, ask, err := p.asked(stage.Name)
	must(err)
	if id == "" {
		t.Fatal("missing promotion")
	}
	initial := Promotion{Ask: ask, ID: id, Plan: candidate, State: PromotionStateDeploying, Accepted: time.Now().UTC()}
	must(p.report(ctx, stage, &PromotionReport{Past: []Promotion{initial}}))
	var repair string
	var rows []continuityRow
	for _, action := range actions {
		t.Log(action)
		switch action {
		case "Crash":
			p, l = nil, nil
		case "Restart":
			w := restartFromGit(t, remote)
			head, _, err := w.sync(ctx, "main")
			must(err)
			l = &lander{Trib: w, branch: "main", stage: "fast"}
			p = &promoter{Trib: w, branch: "main"}
			must(l.restoreQueue(ctx))
			if repair != "" && !l.report.Quarantine.open() {
				t.Fatal("claimed history lost the repair")
			}
			must(l.resume(head))
		case "Compact":
			must(a.repo.fetch(ctx, "main"))
			writer := newEventLog(a.repo, "main")
			_, err := writer.read()
			must(err)
			writer.since = 2 * keepEvents
			must(writer.add(ctx, []Event{{Kind: "compact"}}, nil))
		case "Repair":
			l.retry.confirmed = true
			_, err := l.quarantine(ctx, broken, 1)
			must(err)
			repair = a.remoteMain()
			if repair == broken {
				t.Fatal("main not repaired")
			}
		case "Land":
			must(l.repo.fetch(ctx, "main"))
			scan, err := l.repo.scan("main", repair)
			must(err)
			if len(scan.requests) != 1 || string(scan.requests[0].id()) != marker {
				t.Fatal("pending work lost")
			}
			plan, err := l.planLanding(pendingWork(repair, scan.requests), &attempt{head: repair})
			must(err)
			if plan == nil {
				t.Fatal("no plan")
			}
			ready, err := l.prepareLanding(ctx, plan)
			must(err)
			if ready == nil {
				t.Fatal("landing failed checks")
			}
			commits, err := ready.apply(ctx)
			must(err)
			if len(commits) != 1 || commits[0] != a.remoteMain() {
				t.Fatal("landing lost")
			}
		case "Launch", "ArmCrash", "Collect", "Confirm":
			if action == "ArmCrash" {
				must(os.WriteFile(a.log+".steps.stop", nil, 0600))
			}
			if action == "Confirm" {
				prod.running.Store(candidate)
			}
			must(p.repo.fetch(ctx, "main"))
			head, err := p.repo.newest("main")
			must(err)
			currentConfig, err := p.repo.config(head)
			must(err)
			deploy, err := currentConfig.Stage("production")
			must(err)
			advance := func() {
				must(p.advance(ctx, currentConfig, head, deploy))
				p.steps.wg.Wait()
			}
			advance()
			if action == "Confirm" {
				eventually(t, "confirmed after restart", func() bool {
					rep, err := p.repo.promotions(stage.Name)
					must(err)
					if rep.answer(id).State == PromotionStateDone {
						return true
					}
					advance()
					return false
				})
			}
			if action == "ArmCrash" {
				must(os.Remove(a.log + ".steps.stop"))
				p, l = nil, nil
			}
		default:
			t.Fatalf("unknown recovery action %s", action)
		}
		must(a.repo.fetch(ctx, "main"))
		rep, err := a.repo.promotions(stage.Name)
		must(err)
		current := rep.answer(id)
		if current.ID != id || current.Plan != candidate {
			t.Fatal("lost pinned promotion")
		}
		row := continuityRow{Action: action, Marker: a.atRemote(ref) == marker, Queue: "broken", Phase: "ready"}
		files := strings.Fields(a.files())
		if !slices.Contains(files, "broken") {
			row.Queue = "repaired"
			if slices.Contains(files, "waiting") {
				row.Queue = "landed"
			}
			if l != nil {
				q := l.report.Quarantine
				row.Restored = q.open() && q.Commit == repair && slices.Equal(q.undecided(), []string{broken})
				if !row.Restored {
					t.Fatalf("lost suspect: %+v", q)
				}
			}
		}
		if row.Marker != (row.Queue != "landed") {
			t.Fatal("marker disagrees with main")
		}
		for effect := range strings.FieldsSeq(a.stepped()) {
			if effect != id {
				t.Fatal("wrong promotion ran")
			}
			row.Effects++
		}
		switch {
		case current.State == PromotionStateDone:
			row.Phase = "done"
		case rep.needsReview():
			row.Phase = "held"
		case current.Rollout != nil && current.Rollout.Done == 1:
			row.Phase = "confirm"
		case current.Rollout != nil && current.Rollout.Running == "release":
			row.Phase = "running"
		}
		if row.Effects > 1 || row.Phase == "done" && row.Effects != 1 {
			t.Fatalf("unsafe deployment: %+v", row)
		}
		if action == "Collect" {
			want := "confirm"
			if p.steps.by[stage.Name] == nil {
				want = "held"
			}
			if row.Phase != want {
				t.Fatalf("after collection: %+v, want %s", row, want)
			}
		}
		rows = append(rows, row)
	}
	return rows
}
