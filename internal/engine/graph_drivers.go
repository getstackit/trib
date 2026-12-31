package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/getstackit/trib/adapter"
)

// Each driver gets the same snapshot. Collect answers in configuration order
// regardless of which finishes first. No driver can extend another's timeout.
func (r Repo) dependencyGraph(ctx context.Context, drivers []string, q adapter.GraphRequest) (map[string]adapter.GraphInputs, graphEdges, string) {
	type result struct {
		answer adapter.GraphAnswer
		err    error
	}
	results := make([]result, len(drivers))
	var wg sync.WaitGroup
	for i, driver := range drivers {
		wg.Go(func() {
			out := &results[i]
			out.err = r.askAdapter(ctx, "trib-graph-"+driver, q, &out.answer)
			if out.err != nil {
				return
			}
			for _, c := range out.answer.Checks {
				if !slices.ContainsFunc(q.Checks, func(check adapter.GraphCheck) bool { return c.Name == check.Name }) {
					out.err = fmt.Errorf("unknown check %q", c.Name)
					return
				}
			}
		})
	}
	wg.Wait()

	byName := map[string]adapter.GraphInputs{}
	edges := graphEdges{}
	covered := map[string]int{}
	var problems []string
	for i, out := range results {
		if out.err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", drivers[i], out.err))
			continue
		}
		edges.add(out.answer.Nodes)
		for _, c := range out.answer.Checks {
			if len(drivers) == 1 {
				byName[c.Name] = c
				continue
			}
			// A missing answer is never a vote to narrow inputs. Globs
			// are unsafe to combine: one exclusion can cancel another
			// driver's required files.
			if c.Problem != "" {
				problems = append(problems, fmt.Sprintf("%s (%s): %s", drivers[i], c.Name, c.Problem))
				continue
			}
			merged := byName[c.Name]
			merged.Name = c.Name
			merged.Files = append(merged.Files, c.Files...)
			merged.Packages = append(merged.Packages, c.Packages...)
			if c.CoversChanges {
				covered[c.Name]++
			}
			merged.CoversChanges = covered[c.Name] == len(drivers)
			byName[c.Name] = merged
		}
	}
	return byName, edges, strings.Join(problems, "\n")
}
