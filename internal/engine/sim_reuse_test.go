package engine

import (
	"io"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

// Keep the pass and target independent. TLC needs equality of keys and
// platforms, not a second implementation of Git trees or evidence keys.
type reuseTrace struct {
	Seed                     uint64
	Source, Commit, Evidence string
	Proof, Target            EvidenceKey
	On, Worker               Platform
	Anywhere                 bool
	Steps                    []string
}

// Stage skips identify the actual checked tree. Landing events name a
// branch tip instead, so they cannot supply this observation.
func (tr *simulationTrace) skipped(w *world, e Event) {
	repo := w.judge.repo
	config, err := repo.config(e.Commit)
	if err != nil {
		w.fail("stage config: %v", err)
		return
	}
	stage, err := config.Stage(e.Stage)
	if err != nil {
		w.fail("stage for skipped check: %v", err)
		return
	}
	checks, err := newTrib(repo, simBackend{party: w.judge}, io.Discard).planChecks(config, stage, e.Commit, nil)
	if err != nil {
		w.fail("planning skipped check: %v", err)
		return
	}
	for _, c := range checks {
		if c.name != e.Check {
			continue
		}
		for _, pass := range parseTrailers(w.judge.message(e.Evidence)) {
			if pass.check != e.Check {
				continue
			}
			tr.Reuse = append(tr.Reuse, reuseTrace{
				Seed: tr.Seed, Source: "commit", Commit: e.Commit, Evidence: e.Evidence,
				Proof: pass.key, Target: c.key, On: pass.on, Worker: simPlatform, Anywhere: c.Anywhere,
				Steps: []string{"select", "use"},
			})
			return
		}
	}
	w.fail("no %s trailer for skip at event %d on %s", e.Check, e.N, e.Evidence)
}

func traceWatcher(t *testing.T, f *fixture, stage string) *Trib {
	t.Helper()
	w := newTrib(f.repo, f.backend, f.out)
	w.decide()
	if _, _, err := w.sync(t.Context(), "main"); err != nil {
		t.Fatal(err)
	}
	w.events = newRecorder(w.repo, "main")
	w.events.log.writer = newWriter()
	w.live = &reporter{events: w.events}
	if err := w.openStage(t.Context(), stage, true); err != nil {
		t.Fatal(err)
	}
	return w
}

func flushTrace(t *testing.T, w *Trib) {
	t.Helper()
	if err := w.events.flush(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
}

// An immutable request survives a clean failure and a change of watcher.
// Observe both the decision to carry its trailer and the fresh execution.
func requestReuse(t *testing.T) []reuseTrace {
	a, b := twoMachines(t)
	head, c, proof := submitWithProof(t, a)
	passes := parseTrailers(proof)
	if len(passes) != 1 {
		t.Fatalf("expected one request pass, got %d", len(passes))
	}
	first := traceWatcher(t, a, c.kind)
	var probes []reuseTrace
	tr := reuseTrace{Source: "request", Commit: head, Evidence: head, Proof: passes[0].key,
		Target: c.key, On: passes[0].on, Worker: thisPlatform, Anywhere: c.Anywhere}
	plan := func(w *Trib, pass evidence, row *reuseTrace) plannedCheck {
		p := c
		w.requestProof(&p, []Request{{marker: RequestID(head), proofs: []evidence{pass}}})
		decision := "reject"
		if p.evidence != "" {
			decision = "select"
		}
		row.Steps = append(row.Steps, decision)
		return p
	}
	// Present incompatible evidence to Go before the clean failure.
	otherKey, otherMachine := passes[0], passes[0]
	otherKey.key = evidenceKey("other", c.Command())
	otherMachine.on = "other/cpu"
	for _, pass := range []evidence{otherKey, otherMachine} {
		row := tr
		row.Proof, row.On = pass.key, pass.on
		plan(first, pass, &row)
		probes = append(probes, row)
	}
	step := func(name string) { tr.Steps = append(tr.Steps, name) }
	selected := plan(first, passes[0], &tr)
	first.live.cleaned(CleanCheck{Commit: head}, Timing{}, nil,
		[]Disproof{{Key: c.key, Check: c.name, Commit: head, Time: time.Now()}})
	flushTrace(t, first)
	step("disprove")
	if first.doubts(selected) {
		step("blocked")
	} else {
		step("use")
	}

	// Overwrite disposable progress. Only the durable disproof remains.
	if err := a.repo.publish(t.Context(), protocol.Live+c.kind, asJSON(t, Report{Target: head}), true); err != nil {
		t.Fatal(err)
	}
	next := traceWatcher(t, b, c.kind)
	step("restart")
	p := plan(next, passes[0], &tr)
	before := a.runs()
	if _, err := next.runChecks(t.Context(), head, []plannedCheck{p}, nil); err != nil {
		t.Fatal(err)
	}
	if a.runs() == before+1 {
		step("fresh")
	} else {
		step("use")
	}
	flushTrace(t, next)
	plan(next, passes[0], &tr)
	return append(probes, tr)
}
