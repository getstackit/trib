package engine

import (
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"
	"time"
)

var simRolloutTrace = flag.String("sim.rolloutTrace", "", "write rollout reports and step effects for TLC")

type rolloutTrace struct {
	Candidate   string
	Interrupted bool
	Rows        []rolloutRow
}

type rolloutRow struct {
	ID, Commit, Plan        string
	Automatic, Uncertain    bool
	State                   PromotionState
	Running, Attempt, Local string
	Done                    int
	Live                    string
	Effects                 []string
}

func TestRolloutTrace(t *testing.T) {
	if *simRolloutTrace == "" {
		t.Skip("run with script/formal --trace Rollout")
	}
	traces := []rolloutTrace{{Interrupted: true}, {}}
	// rolling runs each fixture in parallel. Wait for both before encoding.
	t.Run("cases", func(t *testing.T) {
		t.Run("interrupted", traces[0].record)
		t.Run("failed", traces[1].record)
	})
	data, err := json.Marshal(traces)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*simRolloutTrace, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (tr *rolloutTrace) record(t *testing.T) {
	command := "echo $TRIB_PROMOTION $TRIB_COMMIT >>LOG"
	if !tr.Interrupted {
		command = "if test -e LOG; then " + command + "; else " + command + "; exit 1; fi"
	}
	a, b, prod, candidate := rolling(t, "release\n    automatic: true", "  release: "+command+"\n")
	tr.Candidate = candidate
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
		m := rep.Past[0]
		id, ask, err := b.asked("production")
		if err != nil || id == "" || id != m.ID || ask.Commit != m.Commit || ask.Automatic != m.Automatic {
			t.Fatalf("request %s %+v and report %+v disagree: %v", id, ask, m, err)
		}
		row := rolloutRow{
			ID: id, Commit: ask.Commit, Plan: m.Plan, Automatic: ask.Automatic, Uncertain: m.Uncertain,
			State: m.State, Live: prod.running.Load().(string), Effects: append([]string{}, strings.Fields(a.stepped())...),
		}
		if r := m.Rollout; r != nil {
			row.Running, row.Attempt, row.Done = r.Running, r.Attempt, r.Done
		}
		if s := p.steps.by["production"]; s != nil {
			row.Local = s.attempt
		}
		tr.Rows = append(tr.Rows, row)
		return rep
	}

	round()
	if tr.Interrupted {
		// Lose the local process after the effect, before collecting its result.
		p = promoter{Trib: b.Trib, branch: "main"}
	}
	rep := round()
	// Advance past the retry delay, preserving the durable outcome.
	past := time.Now().Add(-automaticWait - time.Second)
	rep.Past[0].Ended = &past
	if err := p.report(t.Context(), Stage{Name: "production"}, &rep); err != nil {
		t.Fatal(err)
	}
	if tr.Interrupted {
		round()
		if _, err := a.ask(t.Context(), "production", Ask{From: old, Commit: candidate, Automatic: true, Time: time.Now()}); err != nil {
			t.Fatal(err)
		}
		round()
		a.asks(old, candidate)
	}
	round()
	round() // release finished but the host still runs the old version
	prod.running.Store(candidate)
	eventually(t, "confirmed", func() bool { return round().Past[0].State == PromotionStateDone })
}
