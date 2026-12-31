// Command profile-engine times the four engine shards together.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type event struct {
	Action, Test, Output string
	Time                 time.Time
	Elapsed              float64
}

type result struct {
	finished      time.Time
	serial        string
	longest, last []event
	err           error
}

func summarize(events []event) result {
	var start time.Time
	r := result{serial: "none"}
	for _, e := range events {
		switch e.Action {
		case "start":
			start = e.Time
		case "cont":
			// Nested groups can resume while top-level serial tests still run.
			if r.serial == "none" && !strings.Contains(e.Test, "/") {
				r.serial = fmt.Sprintf("%.2fs", e.Time.Sub(start).Seconds())
			}
		case "pass":
			if e.Test != "" && e.Elapsed > 0 {
				r.last = append(r.last, e)
			}
		}
	}
	longest := slices.Clone(r.last)
	slices.SortStableFunc(longest, func(a, b event) int { return cmp.Compare(b.Elapsed, a.Elapsed) })
	r.longest = longest[:min(3, len(longest))]
	r.last = r.last[max(0, len(r.last)-3):]
	return r
}

func profile(shard int) result {
	cmd := exec.Command("script/test-engine", strconv.Itoa(shard), "-json")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	finished := time.Now()
	var events []event
	for line := range bytes.Lines(data) {
		var e event
		if err := json.Unmarshal(line, &e); err != nil {
			return result{err: err}
		}
		events = append(events, e)
	}
	if err != nil {
		var output strings.Builder
		for _, e := range events {
			output.WriteString(e.Output)
		}
		return result{err: fmt.Errorf("%w\n%s", err, output.String())}
	}
	r := summarize(events)
	r.finished = finished
	return r
}

func names(events []event) string {
	var tests []string
	for _, e := range events {
		tests = append(tests, fmt.Sprintf("%s (%.2fs)", e.Test, e.Elapsed))
	}
	return strings.Join(tests, ", ")
}

func main() {
	start := time.Now()
	var group sync.WaitGroup
	var results [4]result
	for i := range results {
		group.Go(func() { results[i] = profile(i + 1) })
	}
	group.Wait()
	var end time.Time
	failed := false
	for i, r := range results {
		if r.err != nil {
			fmt.Fprintf(os.Stderr, "Shard %d failed: %v\n", i+1, r.err)
			failed = true
		}
		if r.finished.After(end) {
			end = r.finished
		}
	}
	if failed {
		os.Exit(1)
	}
	for i, r := range results {
		fmt.Printf("Shard %d   wall %.2fs   before parallel tests %s   finished %.2fs before suite end\n", i+1, r.finished.Sub(start).Seconds(), r.serial, end.Sub(r.finished).Seconds())
		fmt.Printf("  Longest  %s\n  Last     %s\n", names(r.longest), names(r.last))
	}
}
