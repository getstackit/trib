package engine

import (
	"slices"

	"github.com/getstackit/trib/adapter"
)

// File paths identify the same node wherever they are reported.
type graphEdges map[string][]string

func (e graphEdges) add(nodes []adapter.GraphNode) {
	for _, node := range nodes {
		e[node.Path] = append(e[node.Path], node.DependsOn...)
	}
}

// inputs walks only reachable nodes. Mark on insertion so shared subgraphs,
// cycles and long chains cost at most one visit per file.
func (e graphEdges) inputs(roots []string) (map[string]bool, []string) {
	seen := make(map[string]bool, len(roots))
	var work []string
	add := func(file string) {
		if !seen[file] {
			seen[file] = true
			work = append(work, file)
		}
	}
	for _, root := range roots {
		add(root)
	}
	direct := len(work)
	for i := 0; i < len(work); i++ {
		for _, dep := range e[work[i]] {
			add(dep)
		}
	}
	extra := work[direct:]
	slices.Sort(extra)
	return seen, extra
}
