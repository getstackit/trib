package cli

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"text/tabwriter"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

type runCost struct {
	Run      string                `json:"run"`
	State    string                `json:"state"`
	Branches []string              `json:"branches"`
	Elapsed  float64               `json:"elapsed"`
	Wait     *float64              `json:"meanWait,omitempty"`
	Checks   map[string]*checkCost `json:"checks"`
}
type checkCost struct {
	Start    *float64 `json:"start,omitempty"`
	Seconds  float64  `json:"seconds"`
	Attempts int      `json:"attempts"`
	Reused   bool     `json:"reused"`
	Worker   string   `json:"worker,omitempty"`
	Why      string   `json:"why,omitempty"`
}

func runCosts(events []engine.Event, id string) (runCost, error) {
	r := runCost{Run: id, Checks: map[string]*checkCost{}}
	var from, to time.Time
	var total float64
	var landed int
	for _, e := range events {
		if e.Run != id {
			continue
		}
		switch e.Kind {
		case engine.RunStarted:
			from, r.Branches = e.Time, e.Branches
		case engine.RunEnded:
			to, r.State = e.Time, e.State
		case engine.WorkLanded, engine.HotfixLanded:
			to, r.State = e.Time, "landed"
			total += e.Seconds
			landed++
		case engine.CheckStarted, engine.CheckPassed, engine.CheckFailed, engine.CheckInterrupted, engine.CheckStopped, engine.CheckSkipped:
			c := r.Checks[e.Check]
			if c == nil {
				c = &checkCost{}
				r.Checks[e.Check] = c
			}
			if e.Worker != "" {
				c.Worker = e.Worker
			}
			if e.Why != "" {
				c.Why = e.Why
			}
			switch e.Kind {
			case engine.CheckStarted:
				if c.Start == nil {
					s := max(0, e.Time.Sub(from).Seconds())
					c.Start = &s
				}
			case engine.CheckSkipped:
				c.Reused = true
			default:
				c.Seconds += e.Seconds
				c.Attempts++
			}
		}
	}
	if id == "" || from.IsZero() || to.IsZero() || to.Before(from) {
		return r, fmt.Errorf("no complete history for run %q. Use a finished run ID from trib events -json", id)
	}
	r.Elapsed = to.Sub(from).Seconds()
	if landed > 0 {
		mean := total / float64(landed)
		r.Wait = &mean
	}
	return r, nil
}

func compareRuns(out io.Writer, events []engine.Event, ids []string, asJSON bool) error {
	before, err := runCosts(events, ids[0])
	if err != nil {
		return err
	}
	after, err := runCosts(events, ids[1])
	if err != nil {
		return err
	}
	delta := after.Elapsed - before.Elapsed
	if asJSON {
		return writeJSON(out, struct {
			Before runCost `json:"before"`
			After  runCost `json:"after"`
			Delta  float64 `json:"elapsedDelta"`
		}{before, after, delta})
	}
	for _, r := range []runCost{before, after} {
		fmt.Fprintf(out, "%s  %s, %d branches, %s", r.Run, r.State, len(r.Branches), seconds(r.Elapsed))
		if r.Wait != nil {
			fmt.Fprintf(out, ", mean wait %s", seconds(*r.Wait))
		}
		fmt.Fprintln(out)
	}
	fmt.Fprintf(out, "Change in run time %+.3fs\n", delta)
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "check\tbefore\tafter")
	names := slices.AppendSeq(slices.Collect(maps.Keys(before.Checks)), maps.Keys(after.Checks))
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		fmt.Fprintf(w, "%s\t%s\t%s\n", name, formatCost(before.Checks[name]), formatCost(after.Checks[name]))
	}
	return w.Flush()
}

func formatCost(c *checkCost) string {
	if c == nil {
		return "-"
	}
	text := seconds(c.Seconds)
	if c.Start != nil {
		text += " at +" + seconds(*c.Start)
	}
	if c.Attempts > 1 {
		text += fmt.Sprintf(" (%d tries)", c.Attempts)
	}
	if c.Reused {
		if c.Attempts == 0 {
			return "reused"
		}
		text += ", then reused"
	}
	if c.Worker != "" {
		text += " on " + c.Worker
	}
	if c.Why != "" {
		text += " (" + c.Why + ")"
	}
	return text
}
