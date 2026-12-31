package engine

import (
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

var simQuarantineTrace = flag.String("sim.quarantineTrace", "", "write quarantine transactions for TLC")

type repairTrace struct {
	Seed    uint64
	After   string
	Rows    []repairRow
	restart int // number of successful transactions before the replacement starts
	ids     map[string]int
	changes map[int]change
}

type repairRow struct {
	Kind                  string
	Items, Suspects, Live []int
	Current               bool
}

// Keep the two independent pairs in Quarantine.tla identifiable even
// after the pusher amends its work. Odd numbers introduce real bugs.
func (tr *repairTrace) breakTwice(c *client) {
	plan := func(id string, _ code) *work {
		w := &work{change: &change{id: id, file: "src/a/" + id, uses: "base0"}}
		if strings.HasPrefix(id, "bad") {
			w.bug = "bug"
		}
		return w
	}
	for c.sleep(time.Second, c.name) {
		c.fetch()
		if _, sha, _ := c.repo.tag("confidence/fast"); sha != "" {
			break
		}
	}
	c.pushWith(plan, "good1", "bad1")
	c.awaitQuarantine(c.ctx)
	c.pushWith(plan, "good2", "bad2")
	tr.ids = map[string]int{}
	tr.changes = map[int]change{}
	for i, w := range c.mine {
		n := []int{2, 1, 4, 3}[i]
		tr.ids[w.commit] = n
		tr.changes[n] = *w.change
	}
}

// Compare the commit trailers, the queue in the same push and the
// contents of the tree before the client gets a chance to mend anything.
func (tr *repairTrace) finish(w *world) {
	rank := func(sha string) int {
		n, ok := tr.ids[sha]
		if !ok {
			w.t.Fatalf("seed %d: unexpected quarantine item %.8s", tr.Seed, sha)
		}
		return n
	}
	for i, tx := range w.publications {
		if i == tr.restart {
			tr.Rows = append(tr.Rows, repairRow{Kind: "restart", Items: []int{}, Suspects: []int{}, Live: []int{}})
		}
		var main, queue string
		for _, r := range tx {
			switch r.ref {
			case "refs/heads/main":
				main = r.commit
			case protocol.Queue + "main":
				queue = r.commit
			}
		}
		if main == "" {
			continue
		}
		row := repairRow{Items: []int{}, Suspects: []int{}, Live: []int{}}
		if n := tr.ids[main]; n != 0 {
			row.Kind = "break"
			row.Items = append(row.Items, n)
		} else {
			for line := range strings.Lines(w.judge.message(main)) {
				key, sha, _ := strings.Cut(strings.TrimSpace(line), ": ")
				switch key {
				case quarantineTrailer:
					row.Kind = "repair"
				case backTrailer:
					row.Kind = "restore"
				default:
					continue
				}
				row.Items = append(row.Items, rank(sha))
			}
		}
		if row.Kind == "" {
			continue
		}
		if row.Kind == "repair" && queue != "" {
			var rep QueueReport
			if err := w.judge.repo.readReportAt(protocol.Queue+"main", queue, &rep); err != nil {
				w.t.Fatal(err)
			}
			if q := rep.Quarantine; q.open() {
				row.Current = q.Commit == main
				for _, sha := range q.undecided() {
					row.Suspects = append(row.Suspects, rank(sha))
				}
			}
		}
		tree := w.judge.read(main)
		for n := 1; n <= len(tr.changes); n++ {
			change := tr.changes[n]
			switch change.on(tree) {
			case "all":
				row.Live = append(row.Live, n)
			case "none":
			default:
				w.t.Fatalf("partial change %d at %.8s", n, main)
			}
		}
		tr.Rows = append(tr.Rows, row)
	}
}

func TestSimulationQuarantineTrace(t *testing.T) {
	if *simQuarantineTrace == "" {
		t.Skip("run with script/formal --trace Quarantine")
	}
	traces := []repairTrace{{Seed: 2, After: "quarantine"}, {Seed: 3, After: "put back"}}
	if *traceNightly {
		traces = append(traces, repairTrace{Seed: 6, After: "quarantine"}, repairTrace{Seed: 8, After: "put back"})
	}
	for i := range traces {
		tr := &traces[i]
		w := simulate(t, simOptions{seed: tr.Seed, clients: 2, works: 2, quarantines: true, repairTrace: tr})
		for _, wrong := range w.wrong {
			t.Errorf("seed %d: %v", tr.Seed, wrong)
		}
		if w.seen["crashes at "+tr.After] != 1 || tr.restart == 0 {
			t.Errorf("seed %d: no restart after %s", tr.Seed, tr.After)
		}
	}
	data, err := json.Marshal(traces)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*simQuarantineTrace, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
