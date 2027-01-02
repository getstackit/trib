package engine

import (
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/protocol"
)

var simDeployTrace = flag.String("sim.deployTrace", "", "write staging and production publications for TLC")

type deploymentTrace struct {
	Seed uint64
	Rows []deploymentRow
}

type deploymentRow struct {
	Kind, ID     string
	From, Target int
	Past         []int
}

// Use the remote's transaction order. Read the actual pass history at
// each push and the request separately from the decision that quotes it.
func (tr *deploymentTrace) finish(w *world, place map[string]int) {
	repo := w.judge.repo
	rank := func(commit string) int {
		if place[commit] == 0 {
			w.t.Fatalf("seed %d: %.8s isn't on main", w.seed, commit)
		}
		return place[commit] - 1
	}
	decided := map[string]bool{}
	for _, tx := range w.publications {
		stage := deploymentRow{Past: []int{}}
		for _, r := range tx {
			row := deploymentRow{Past: []int{}}
			switch r.ref {
			case "refs/tags/confidence/fast":
				row.Kind, row.Target = "fast", rank(r.commit)
			case "refs/tags/env/staging":
				row.Kind, row.Target = "site", rank(r.commit)
			case "refs/tags/env/production":
				row.Kind, row.Target = "prod", rank(r.commit)
			case "refs/tags/confidence/staging":
				stage.Kind, stage.Target = "stage", rank(r.commit)
				continue
			case protocol.Passes + "staging":
				out, err := repo.git("log", "--first-parent", "--format=%s", r.commit)
				if err != nil {
					w.t.Fatal(err)
				}
				for sha := range strings.FieldsSeq(out) {
					stage.Past = append(stage.Past, rank(sha))
				}
				continue
			case protocol.Asked + "production":
				var a Ask
				if err := repo.readReportAt(r.ref, r.commit, &a); err != nil {
					w.t.Fatal(err)
				}
				row.Kind, row.ID, row.From, row.Target = "ask", r.commit, rank(a.From), rank(a.Commit)
			case protocol.Done + "production":
				var rep PromotionReport
				if err := repo.readReportAt(r.ref, r.commit, &rep); err != nil {
					w.t.Fatal(err)
				}
				if len(rep.Past) == 0 || decided[rep.Past[0].ID] {
					continue
				}
				a := rep.Past[0]
				if a.State == PromotionStateRefused {
					w.t.Fatalf("unexpected refusal: %+v", a)
				}
				decided[a.ID] = true
				row.Kind, row.ID, row.From, row.Target = "accept", a.ID, rank(a.From), rank(a.Commit)
			default:
				continue
			}
			tr.Rows = append(tr.Rows, row)
		}
		if stage.Kind != "" || len(stage.Past) > 0 {
			tr.Rows = append(tr.Rows, stage)
		}
	}
}

func TestSimulationDeploymentTrace(t *testing.T) {
	if *simDeployTrace == "" {
		t.Skip("run with script/formal --trace Deployment")
	}
	t.Run("delayed", TestDelayedDeployment)
	seeds := []uint64{1}
	if *traceNightly {
		seeds = append(seeds, 2, 4, 6)
	}
	var traces []deploymentTrace
	for _, seed := range seeds {
		tr := deploymentTrace{Seed: seed}
		w := simulate(t, simOptions{seed: seed, clients: 1, works: 5, production: true, staged: true, automatic: true, backs: 2, deploymentTrace: &tr})
		for _, wrong := range w.wrong {
			t.Errorf("seed %d: %v", seed, wrong)
		}
		traces = append(traces, tr)
	}
	data, err := json.Marshal(traces)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*simDeployTrace, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
