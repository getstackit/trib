package engine

import (
	"context"
	"slices"
	"strings"
)

// GraphAdvice is deliberately separate from the planner. These are the Go
// sources a check can reach, not a complete list of its runtime inputs.
type GraphAdvice struct {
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

func (t *Trib) graphAdvice(ctx context.Context, p *ImpactPreview, config *Config, tree string) *GraphAdvice {
	source := tree
	var planned []string
	if p.Planned {
		source, planned = p.Base, p.Files
	}
	g, err := t.repo.goGraph(ctx, source, planned)
	if err != nil {
		return &GraphAdvice{Problem: err.Error()}
	}
	advice := &GraphAdvice{}
	inputs := t.inputBatch()
	defer inputs.indexes.close()
	// The actual checkout tree accounts for ignores, exclusions, mise,
	// and the fallback to all files when a pattern matches nothing.
	selected := map[string]map[string]bool{}
	for _, check := range p.Checks {
		c := config.Used(config.Stages[0], check.Name)
		targets := g.targets(check.Name, c.Run)
		if len(targets) == 0 {
			continue
		}
		advice.Checks = append(advice.Checks, GraphCheck{Name: check.Name, Packages: targets})
		item := &advice.Checks[len(advice.Checks)-1]
		in, err := g.inputs(targets)
		if err != nil {
			item.Problem = err.Error()
			continue
		}
		item.SourcePatterns = in.patterns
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
		for file := range in.files {
			if !files[file] {
				item.Missing = append(item.Missing, file)
			}
		}
		slices.Sort(item.Missing)
		if check.Affected && len(item.Missing) == 0 && len(c.Needs) == 0 {
			item.Outside = in.outside(p.Files, files)
		}
	}
	if len(advice.Checks) == 0 {
		advice.Problem = "no simple go test commands or package lists in trib.go.json for this stage"
	}
	return advice
}

// Only call out a rerun when every edit is to existing Go sources outside
// the graph. Deletions can remove an entire package. An embed may include
// any file underneath its directory, even another package's sources.
func (in *goInputs) outside(changed []string, selected map[string]bool) []string {
	for _, file := range changed {
		if !goPath(file) || in.files[file] || !selected[file] {
			return nil
		}
		for _, dir := range in.embeds {
			if dir == "." || strings.HasPrefix(file, dir+"/") {
				return nil
			}
		}
	}
	return changed
}
