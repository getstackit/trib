package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/engine/gograph"
)

// GraphAdvice never contributes to planning or evidence.
type GraphAdvice struct {
	Driver  string       `json:"driver"`
	Checks  []GraphCheck `json:"checks,omitempty"`
	Problem string       `json:"problem,omitempty"`
}

type GraphCheck struct {
	Name           string   `json:"name"`
	Packages       []string `json:"packages"`
	SourcePatterns []string `json:"source_patterns,omitempty"`
	Missing        []string `json:"missing,omitempty"`
	Outside        []string `json:"outside,omitempty"`
	Problem        string   `json:"problem,omitempty"`
}

func graphRequest(config *Config, tree string, files []string, planned bool) adapter.GraphRequest {
	q := adapter.GraphRequest{Version: adapter.Version, Ask: "graph", Tree: tree, Planned: planned, Files: files}
	stage := config.Stages[0]
	for _, name := range stage.Checks {
		q.Checks = append(q.Checks, adapter.GraphCheck{Name: name, Run: config.Used(stage, name).Run})
	}
	return q
}

func (r Repo) queryGraph(ctx context.Context, driver string, q adapter.GraphRequest) (adapter.GraphAnswer, error) {
	if driver == "go" {
		return gograph.Analyze(ctx, r.commands(), q)
	}
	var answer adapter.GraphAnswer
	err := r.askAdapter(ctx, "trib-graph-"+driver, q, &answer)
	return answer, err
}

func (t *Trib) graphAdvice(ctx context.Context, p *ImpactPreview, config *Config, tree, driver string) *GraphAdvice {
	if driver == "" {
		driver = "go"
	}
	problem := func(err error) *GraphAdvice { return &GraphAdvice{Driver: driver, Problem: err.Error()} }
	source := tree
	if p.Planned {
		// The preview tree contains synthetic blobs for the proposed edits.
		var err error
		source, err = t.repo.tree(p.Base)
		if err != nil {
			return problem(err)
		}
	}
	q := graphRequest(config, source, p.Files, p.Planned)
	answer, err := t.repo.queryGraph(ctx, driver, q)
	if err != nil {
		return problem(err)
	}
	byName := map[string]adapter.GraphInputs{}
	for _, c := range answer.Checks {
		if !slices.Contains(config.Stages[0].Checks, c.Name) {
			return problem(fmt.Errorf("graph driver returned unknown check %q", c.Name))
		}
		byName[c.Name] = c
	}
	advice := &GraphAdvice{Driver: driver}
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
		needed := map[string]bool{}
		for _, file := range deps.Files {
			if !needed[file] && !files[file] {
				item.Missing = append(item.Missing, file)
			}
			needed[file] = true
		}
		slices.Sort(item.Missing)
		// Never suggest narrowing on incomplete information or deletions.
		if check.Affected && deps.CoversChanges && len(needed) > 0 && len(item.Missing) == 0 && len(c.Needs) == 0 &&
			!slices.ContainsFunc(p.Files, func(name string) bool { return !files[name] || needed[name] }) {
			item.Outside = p.Files
		}
	}
	if len(advice.Checks) == 0 {
		advice.Problem = "the graph driver reported no checks for this stage"
	}
	return advice
}
