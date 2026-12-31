// Command trib-graph-ui adds this repository's browser inputs to Go's
// package graph. The design tests serve directories and discover modules
// at runtime, including ones no static import leads to.
package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/git"
)

func main() { adapter.Graph(analyze) }

const ui = "internal/ui/"

func analyze(ctx context.Context, q adapter.GraphRequest) (adapter.GraphAnswer, error) {
	if !git.IsID(q.Tree) {
		return adapter.GraphAnswer{}, fmt.Errorf("need a Git tree ID")
	}
	names, err := (git.Repository{}).Run(ctx, "ls-tree", "-rz", "--name-only", q.Tree, "--", ui)
	if err != nil {
		return adapter.GraphAnswer{}, err
	}
	return inputs(q, strings.Split(names, "\x00")), nil
}

func inputs(q adapter.GraphRequest, names []string) adapter.GraphAnswer {
	if q.Planned {
		names = append(names, q.Files...)
	}
	slices.Sort(names)
	browser, embedded := []string{}, []string{}
	for _, name := range slices.Compact(names) {
		switch {
		case strings.HasPrefix(name, ui+"web/"), strings.HasPrefix(name, ui+"host/"):
			browser = append(browser, name)
			embedded = append(embedded, name)
		case strings.HasPrefix(name, ui+"templates/"):
			embedded = append(embedded, name)
		case strings.HasPrefix(name, ui+"test/"), strings.HasPrefix(name, ui+"design/testdata/"):
			browser = append(browser, name)
		}
	}
	// TestPageHasTheLibraryOfItsSource compares the bundle to these inputs.
	viewer := []string{ui + "viewer/build.mjs", ui + "viewer/entry.mjs", ui + "viewer/package-lock.json", ui + "viewer/to-html.mjs"}
	const bundle = ui + "web/vendor/diffs.js"
	a := adapter.GraphAnswer{Checks: []adapter.GraphInputs{}}
	if q.SupportsNodes && slices.Contains(browser, bundle) {
		a.Nodes = []adapter.GraphNode{{Path: bundle, DependsOn: viewer}}
	} else {
		browser = append(browser, viewer...)
	}
	// For changes to Go sources outside the UI, the engine and adapter
	// tests have no browser inputs to add to the Go driver's answer.
	onlyGo := len(q.Files) > 0 && !slices.ContainsFunc(q.Files, func(name string) bool {
		return !strings.HasSuffix(name, ".go") || strings.HasPrefix(name, ui)
	})
	for _, c := range q.Checks {
		var files []string
		switch c.Name {
		case "test", "test-2", "test-3", "test-4", "test-adapters":
			if onlyGo {
				a.Checks = append(a.Checks, adapter.GraphInputs{Name: c.Name, Files: []string{}, CoversChanges: true})
			}
			continue
		case "page":
			files = browser
		case "test-packages":
			files = slices.Concat(browser, embedded)
			slices.Sort(files)
			files = slices.Compact(files)
		case "quickstart":
			files = embedded
		default:
			continue
		}
		a.Checks = append(a.Checks, adapter.GraphInputs{Name: c.Name, Files: files, CoversChanges: onlyGo, Packages: []string{"internal/ui"}})
	}
	return a
}
