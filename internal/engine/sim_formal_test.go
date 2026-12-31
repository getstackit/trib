package engine

import (
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/protocol"
)

var simTrace = flag.String("sim.trace", "", "write the two-client landing trace for TLC")

// Keep push boundaries, even if the watcher did not hear the reply.
// Only successful changes to main and the request slots are visible.
func TestSimulationLandingTrace(t *testing.T) {
	if *simTrace == "" {
		t.Skip("run with script/formal --trace")
	}
	w := simulate(t, simOptions{seed: 7, clients: 2, works: 1})
	for _, wrong := range w.wrong {
		t.Error(wrong)
	}
	var trace [][]string
	for _, tx := range w.publications {
		var changes []string
		for _, r := range tx {
			if r.ref == "refs/heads/main" {
				changes = append(changes, "main")
			}
			if branch, ok := strings.CutPrefix(r.ref, protocol.RequestPrefix("main")); ok {
				if r.commit == "" {
					changes = append(changes, "-"+branch)
				} else {
					changes = append(changes, "+"+branch)
				}
			}
		}
		if len(changes) > 0 {
			trace = append(trace, changes)
		}
	}
	data, err := json.Marshal(trace)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*simTrace, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
