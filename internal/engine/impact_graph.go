package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
)

// GraphAdvice never contributes to planning or evidence.
type GraphAdvice struct {
	Driver  string       `json:"driver,omitempty"`
	Drivers []string     `json:"drivers,omitempty"`
	Checks  []GraphCheck `json:"checks,omitempty"`
	Problem string       `json:"problem,omitempty"`
}

type GraphCheck struct {
	Name           string   `json:"name"`
	Packages       []string `json:"packages"`
	SourcePatterns []string `json:"source_patterns,omitempty"`
	Transitive     []string `json:"transitive,omitempty"`
	Missing        []string `json:"missing,omitempty"`
	Outside        []string `json:"outside,omitempty"`
	Problem        string   `json:"problem,omitempty"`
}

func graphRequest(config *Config, tree string, files []string, planned bool) adapter.GraphRequest {
	q := adapter.GraphRequest{Version: adapter.Version, Ask: "graph", SupportsNodes: true, Tree: tree, Planned: planned, Files: files}
	stage := config.Stages[0]
	for _, name := range stage.Checks {
		q.Checks = append(q.Checks, adapter.GraphCheck{Name: name, Run: config.Used(stage, name).Run})
	}
	return q
}

func (t *Trib) graphAdvice(ctx context.Context, p *ImpactPreview, config *Config, tree string, drivers []string) *GraphAdvice {
	if len(drivers) == 0 {
		return &GraphAdvice{Problem: "no graph driver configured, set adapters.graph or use -graph-driver"}
	}
	advice := &GraphAdvice{Drivers: drivers}
	if len(drivers) == 1 {
		advice.Driver = drivers[0]
	}
	source := tree
	if p.Planned {
		// The preview tree contains synthetic blobs for the proposed edits.
		var err error
		source, err = t.repo.tree(p.Base)
		if err != nil {
			advice.Problem = err.Error()
			return advice
		}
	}
	q := graphRequest(config, source, p.Files, p.Planned)
	byName, edges, problem := t.repo.dependencyGraph(ctx, drivers, q)
	advice.Problem = problem
	inputs := t.inputBatch()
	defer inputs.indexes.close()
	// Compare with the actual checkout, including excludes, ignores and mise.
	selected := map[string]map[string]bool{}
	for _, check := range p.Checks {
		deps, ok := byName[check.Name]
		if !ok {
			continue
		}
		c := config.Used(config.Stages[0], check.Name)
		advice.Checks = append(advice.Checks, GraphCheck{Name: check.Name, Packages: deps.Packages, SourcePatterns: deps.SourcePatterns, Problem: deps.Problem})
		item := &advice.Checks[len(advice.Checks)-1]
		if item.Problem != "" {
			continue
		}
		if t.live.short(check.Name, c) {
			item.Problem = "declared files were disproved by a clean run"
			continue
		}
		got, err := inputs.filesFor(plannedCheck{name: check.Name, Check: c}, tree, false)
		if err != nil {
			item.Problem = err.Error()
			continue
		}
		if got.note != "" {
			item.Problem = got.note
			continue
		}
		if selected[got.tree] == nil {
			list, err := t.repo.commands().Run(ctx, "ls-tree", "-rz", "--name-only", got.tree)
			if err != nil {
				item.Problem = err.Error()
				continue
			}
			files := map[string]bool{}
			for name := range strings.SplitSeq(list, "\x00") {
				files[name] = true
			}
			selected[got.tree] = files
		}
		files := selected[got.tree]
		needed, extra := edges.inputs(deps.Files)
		item.Transitive = extra
		if len(extra) > 0 {
			// The driver's suggested globs may omit inputs found via an edge.
			item.SourcePatterns = nil
		}
		for file := range needed {
			if !files[file] {
				item.Missing = append(item.Missing, file)
			}
		}
		slices.Sort(item.Missing)
		// Never suggest narrowing on incomplete information or deletions.
		if check.Affected && deps.CoversChanges && len(needed) > 0 && len(item.Missing) == 0 && len(c.Needs) == 0 &&
			!slices.ContainsFunc(p.Files, func(name string) bool { return !files[name] || needed[name] }) {
			item.Outside = p.Files
		}
	}
	if len(advice.Checks) == 0 && advice.Problem == "" {
		advice.Problem = "the graph driver reported no checks for this stage"
	}
	return advice
}
