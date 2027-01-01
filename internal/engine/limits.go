package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// limits says when a check that goes on for too long is stopped. Without that, one that
// hangs would keep everything behind it from landing.
type limits struct {
	// times is how many times as long as usual a check can take, and again is that for the
	// second try. Zero is no limit.
	times, again float64
	// least is what it gets at least, since a check from nothing takes much longer than one
	// that can start from what earlier runs left.
	least time.Duration
}

var watchLimits = limits{times: 3, again: 2, least: 15 * time.Minute}

// Local passes help order checks but cannot tell us when a worker has hung.
// Prefer landing history. A project that rarely lands can use stage runs.
func (c *plannedCheck) estimate(live *reporter, timings []Timing) {
	c.workerSeconds = medianDuration(c.name, timings, 3, "land")
	if c.workerSeconds == 0 {
		c.workerSeconds = live.runDuration(c.kind, c.name)
	}
	c.typical = typicalDuration(c.name, timings)
	if c.typical == 0 {
		c.typical = c.workerSeconds
	}
}

// of returns how long a check can run, or zero for as long as it likes. Later stages give
// way to others and don't hold up anything, so those only have a limit that trib.yaml sets.
func (l limits) of(c plannedCheck) time.Duration {
	if c.Limit > 0 {
		return c.Limit
	}
	times := l.times
	if c.second {
		times = l.again
	}
	if times == 0 || c.workerSeconds == 0 || c.rank > 0 || c.outside {
		return 0 // it isn't known how long it takes until it has passed a few times
	}
	least := l.least
	if c.RunsOn != "" {
		// Leave room for a cold runner.
		least = max(least, leastBuild)
	}
	return max(time.Duration(times*c.workerSeconds*float64(time.Second)), least)
}

// cutOff says why a check was stopped.
func (c plannedCheck) cutOff() string {
	why := fmt.Sprintf("trib stopped %s after %s", c.name, round(c.late))
	if c.Limit > 0 {
		return why + ", which is its limit in trib.yaml"
	}
	return why + fmt.Sprintf(", since it usually takes %s", round(time.Duration(c.workerSeconds*float64(time.Second))))
}

// overdue says which of the failed checks were stopped because they took too long.
func overdue(failed []plannedCheck) string {
	var why strings.Builder
	for _, c := range failed {
		if c.late > 0 {
			why.WriteString("; " + c.cutOff())
		}
	}
	return why.String()
}

// A configured limit and a reported test failure are both conclusive,
// even when the worker also says it stopped the command.
func (c plannedCheck) automaticTimeout() bool {
	return c.late > 0 && c.Limit == 0 && !c.second && !c.outside && c.rank == 0 && len(c.tests.failed()) == 0
}

// The first wave has finished, so it no longer competes for worker slots.
// Keep its passes and retry the slow checks once on the same merge, using
// fresh checkouts. A second timeout follows normal failure isolation.
func (t checkRun) retrySlowChecks(ctx context.Context, commit string, checks, failed []plannedCheck, trailers []string, note func(int, func(*CheckStatus))) ([]string, error) {
	t.retryTimeouts = false
	var retry []plannedCheck
	var at []int
	slow := names(failed)
	for i, c := range checks {
		if slices.Contains(slow, c.name) {
			c.keep = false
			c.miss = "trying again after the automatic timeout"
			retry, at = append(retry, c), append(at, i)
		}
	}
	fmt.Fprintf(t.out, "trying %s again after the automatic timeout, before splitting the batch\n", strings.Join(slow, ", "))
	again, err := t.execute(ctx, commit, retry, func(i int, change func(*CheckStatus)) {
		note(at[i], change)
	})
	if err != nil {
		return nil, err
	}
	for i, j := range at {
		trailers[j] = again[i]
	}
	return trailers, nil
}
