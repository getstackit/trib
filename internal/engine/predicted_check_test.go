package engine

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

func TestPredictedCheckLandsWithBothPasses(t *testing.T) {
	a := newFixture(t)
	at, err := a.repo.steps()
	if err != nil {
		t.Fatal(err)
	}
	// Keep a normal check in progress until the extra checkout has run.
	// The two waits are bounded so a missing prediction fails the test.
	wait := func(path string) string {
		return "i=0; while test $i -lt 200; do test -s '" + path + "' && break; sleep 0.025; i=$((i+1)); done"
	}
	a.write("trib.yaml", fmt.Sprintf(`checks:
  good:
    anywhere: true
    files: [src]
    run: |
      if test -e src/mine; then
        if test -e src/theirs; then echo ran >> %s; else %s; fi
      fi
      sleep 0.02
  other:
    files: [src/mine]
    run: |
      if test -e src/mine; then %s; sleep 0.3; fi
stages:
  - name: fast
    checks: [good, other]
`, a.log, wait(at.log+".shadow"), wait(a.log)))
	a.write("src/base", "")
	a.commit("config")
	// Three historical worker timings, with distinct inputs.
	for i := range 3 {
		head := a.git("rev-parse", "HEAD")
		a.write("src/base", fmt.Sprint(i))
		a.commit("work")
		tip := a.git("rev-parse", "HEAD")
		tr := trailer("good", evidenceKey(tip, "old"), 20*time.Second, thisPlatform)
		merge, err := a.repo.makeLanding(git.TreeID(a.git("write-tree")), git.CommitID(head), Request{Branch: "old", SHA: tip}, []string{tr}, protocol.Landing{Together: 1, Waited: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		a.git("update-ref", "refs/heads/main", merge)
	}
	a, b := shareFixture(t, a)
	b.onTop("theirs", "origin/main", "src/theirs")
	b.handOver()
	a.git("config", "--local", "trib.predict", "good")
	a.git("switch", "-qc", "mine")
	a.write("src/mine", "")
	opts := CommitOptions{Target: "main", Shadow: true}
	start := func() *exec.Cmd { return exec.Command(os.Args[0], "commit", "-worker", "-shadow") }
	if err := a.CommitInSteps(t.Context(), opts, []string{"-m", "work"}, 0, start); err != nil {
		t.Fatalf("%v\n%s", err, a.out)
	}
	msg := a.git("log", "-1", "--format=%B")
	p := readPredictions(msg)["good"]
	trial := readTrial(msg)
	proofs, _ := collect([]*pastCommit{{proofs: parseTrailers(msg)}})
	if trial.state != "passed" || trial.key != p.Queue || p.Queue == p.Tip || len(proofs[p.Tip]) == 0 || len(proofs[p.Queue]) == 0 || a.runs() != 1 {
		t.Fatalf("expected an extra pass alongside the staged pass:\n%s\n%s", msg, a.out)
	}
	b.mustTick()
	a.handOver()
	b.mustTick()
	a.wantLanded("old old old theirs mine")
	stats, err := a.EvidenceStats(t.Context(), "main", EvidenceOptions{Runs: 1})
	if err != nil {
		t.Fatal(err)
	}
	c := stats.Checks["good"]
	if got := c.Trials; got == nil || got.Attempts != 1 || got.Matched != 1 || got.Passed != 1 || got.Seconds != trial.run.Seconds() || c.Reused != 1 || a.runs() != 1 {
		t.Fatalf("landing did not reuse predicted pass: %+v, %+v\n%s", got, c, b.out)
	}
}

func TestPredictionBudget(t *testing.T) {
	var times []Timing
	for _, seconds := range []float64{20, 20, 100} {
		times = append(times, Timing{By: "land", Checks: []CheckTime{{Name: "unit", Seconds: seconds, State: CheckStatePassed}}})
	}
	if predictionBudget("unit", time.Second, times[:2]) != 0 || predictionBudget("unit", 10*time.Second, times) != 0 || predictionBudget("unit", 0, times) != 0 || predictionBudget("unit", time.Second, times) != 10*time.Second {
		t.Fatal("need three worker timings and a local pass faster than half their median")
	}
	times[0].Checks[0].Seconds = 100
	if predictionBudget("unit", time.Second, times) != 30*time.Second {
		t.Fatal("unbounded check")
	}
	times[0].By = "commit"
	if predictionBudget("unit", time.Second, times) != 0 {
		t.Fatal("included agent timings")
	}
}

func TestPredictionCannotReplaceBranchChecks(t *testing.T) {
	f := newFixture(t)
	f.write("mine", "")
	s, err := f.staging(CommitOptions{Target: "main"})
	if err != nil {
		t.Fatal(err)
	}
	at, err := f.repo.steps()
	if err != nil {
		t.Fatal(err)
	}
	c := plannedCheck{name: "good", Check: s.config.Used(s.stage, "good"), kind: s.stage.Name}
	c.key = evidenceKey(s.tree, c.Command())
	f.write("broken", "")
	tree := f.git("write-tree")
	key := evidenceKey(tree, c.Command())
	try := func(p prediction, tree string) predictionResult {
		at.savePredictions(s.id(false), s.target, tree, map[string]prediction{"good": p})
		return f.tryPrediction(t.Context(), s, c, nil, time.Second)
	}
	p := prediction{c.key, c.key, key, 4}
	if try(p, tree).name != "" {
		t.Fatal("ran with a busy queue")
	}
	p.Ahead = 1
	if try(p, s.tree).name != "" {
		t.Fatal("ran on the wrong files")
	}
	if try(prediction{c.key, c.key, c.key, 0}, s.tree).name != "" || f.runs() != 0 {
		t.Fatal("ran on unchanged files")
	}
	r := try(p, tree)
	if r.state != "failed" || f.runs() != 1 {
		t.Fatal(r)
	}
	original := trailer(c.name, c.key, time.Second, thisPlatform)
	for _, state := range []string{"failed", "stopped", "passed"} {
		trial := predictedCheck{done: make(chan predictionResult, 1)}
		r.state = state
		trial.done <- r
		var err error
		if state == "passed" {
			err = ErrChecksFailed
		}
		got := trial.finish(io.Discard, []string{original}, err)
		if got[0] != original || len(parseTrailers(strings.Join(got, "\n"))) != 1 {
			t.Fatal(got)
		}
	}
}

func TestPredictionNeedsAnIdleSlot(t *testing.T) {
	f := newFixture(t)
	local := newLocal(f.repo, 1)
	local.budget = &checkBudget{dir: t.TempDir(), slots: 1}
	slot, err := local.budget.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer slot.Close()
	if _, err := local.run(t.Context(), Job{}, io.Discard, true); !errors.Is(err, errBusy) {
		t.Fatal(err)
	}
}

func TestPredictionStatsRequireRealPasses(t *testing.T) {
	tip := tipEvidence{trial: readTrial("Trib-Predicted: unit key passed 2s"), waited: 12}
	var counts EvidenceCounts
	if counts.observe(tip, true) || counts.Trials != nil {
		t.Fatal("claimed a pass without evidence")
	}
	tip.tipPasses = []evidence{{check: "unit", key: "key", run: 2 * time.Second}}
	if counts.observe(tip, false) || !counts.observe(tip, true) {
		t.Fatal("only a pass with matching inputs and no rerun can count")
	}
	for _, state := range []string{"stopped", "failed"} {
		tip.trial = readTrial("Trib-Predicted: unit key " + state + " 3s")
		if counts.observe(tip, true) {
			t.Fatal(state)
		}
	}
	if got := *counts.Trials; got != (TrialCounts{Attempts: 4, Passed: 2, Stopped: 1, Matched: 1, Seconds: 10, WaitedSeconds: 48}) {
		t.Fatal(got)
	}
}
