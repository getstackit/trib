package engine

import (
	"encoding/json"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

var simTrace = flag.String("sim.trace", "", "write successful transactions for TLC")
var traceNightly = flag.Bool("sim.traceNightly", false, "include more schedules in the TLC trace suite")

type protocolCase struct {
	Fault   string
	Actions []string
}

func runCounterexamples(t *testing.T, data string, replay func(protocolCase, *testing.T)) {
	t.Helper()
	if data == "" {
		t.Skip("run with script/formal --counterexamples")
	}
	var cases []protocolCase
	if err := json.Unmarshal([]byte(data), &cases); err != nil || len(cases) == 0 {
		t.Fatalf("invalid schedules: %v", err)
	}
	for _, schedule := range cases {
		t.Run(schedule.Fault, func(t *testing.T) { replay(schedule, t) })
	}
}

type simulationTrace struct {
	Seed    uint64
	Initial string
	Pushes  []tracePush
	Reuse   []reuseTrace
}

type tracePush struct {
	at                          time.Time
	Quiet                       bool
	Writer                      int
	Claim, Report, Atomic, Lost bool
	Base, Main                  string
	Markers                     []markerChange
	Landed                      []string
}

type markerChange struct {
	Branch, Old, New string
	Fallback         bool
}

// Called under world.mu, in the same order as checkPublications. Keep
// missing leases distinct from a lease expecting an absent ref.
func (tr *simulationTrace) record(p *party, refs []pushed, args []string, lost bool) {
	tx := tracePush{at: time.Now(), Atomic: slices.Contains(args, "--atomic"), Lost: lost, Markers: []markerChange{}, Landed: []string{}}
	if p.name == "watcher" {
		tx.Writer = p.number + 1
	}
	lease := func(ref string) string {
		for _, arg := range args {
			if old, ok := strings.CutPrefix(arg, "--force-with-lease="+ref+":"); ok {
				return old
			}
		}
		return "unleased"
	}
	for _, r := range refs {
		switch r.ref {
		case "refs/heads/main":
			tx.Base, tx.Main = lease(r.ref), r.commit
		case protocol.Queue + "main":
			tx.Report = true
		default:
			branch, direct := strings.CutPrefix(r.ref, protocol.RequestPrefix("main"))
			if !direct {
				var fallback bool
				branch, fallback = strings.CutPrefix(r.ref, "refs/heads/"+protocol.RequestBranchPrefix("main"))
				if !fallback {
					continue
				}
			}
			tx.Markers = append(tx.Markers, markerChange{branch, lease(r.ref), r.commit, !direct})
		}
	}
	tr.Pushes = append(tr.Pushes, tx)
}

// Read what actually landed independently of the request leases, while
// the judge still has the origin's objects. One push can land two merges.
func (tr *simulationTrace) finish(w *world) {
	tr.Initial = w.initial
	base := w.initial
	for i := range tr.Pushes {
		tx := &tr.Pushes[i]
		if tx.Main == "" {
			continue
		}
		landings, err := w.judge.repo.landings(base+".."+tx.Main, "", 3)
		if err != nil {
			w.fail("reading landed markers: %v", err)
			return
		}
		for _, l := range landings {
			tx.Landed = append(tx.Landed, l.ID)
		}
		base = tx.Main
	}
	tr.Pushes = slices.DeleteFunc(tr.Pushes, func(tx tracePush) bool {
		return !tx.Claim && tx.Main == "" && len(tx.Markers) == 0
	})
}

func TestSimulationLandingTrace(t *testing.T) {
	if *simTrace == "" {
		t.Skip("run with script/formal --trace")
	}
	seeds := []uint64{1, 3, 5, 9, 14}
	if *simSeed != 0 {
		seeds = []uint64{*simSeed}
	} else if *traceNightly {
		seeds = nil
		for seed := uint64(1); seed <= 16; seed++ {
			seeds = append(seeds, seed)
		}
	}
	var traces []simulationTrace
	for _, seed := range seeds {
		tr := simulationTrace{Seed: seed}
		w := simulate(t, simOptions{seed: seed, clients: 2, works: 1, handovers: 1, net: 3, trace: &tr})
		for _, wrong := range w.wrong {
			t.Errorf("seed %d: %v", seed, wrong)
		}
		traces = append(traces, tr)
	}
	data, err := json.Marshal(struct {
		Simulations []simulationTrace
		Requests    []reuseTrace
	}{traces, requestReuse(t)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*simTrace, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
