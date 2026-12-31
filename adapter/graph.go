package adapter

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// GraphRequest asks for the transitive inputs of first-stage checks. Read
// paths from Tree with Git. For planned edits Tree holds the target's real
// contents and Files may include new paths that don't exist yet.
type GraphRequest struct {
	Version int          `json:"version"`
	Ask     string       `json:"ask"` // "graph"
	Tree    string       `json:"tree"`
	Planned bool         `json:"planned"`
	Files   []string     `json:"files"`
	Checks  []GraphCheck `json:"checks"`
}

// GraphCheck.Run identifies a task. Never execute it.
type GraphCheck struct {
	Name string `json:"name"`
	Run  string `json:"run"`
}

type GraphAnswer struct {
	Checks []GraphInputs `json:"checks"` // omit checks the driver doesn't understand
}

// GraphInputs is the part of a check's dependency graph useful to trib.
// Files are exact repository paths, including transitive dependencies.
// CoversChanges means every changed path is in the driver's domain, even
// when some are outside Files. Leave false when uncertain.
type GraphInputs struct {
	Name           string   `json:"name"`
	Files          []string `json:"files"`
	CoversChanges  bool     `json:"covers_changes,omitempty"`
	Packages       []string `json:"packages,omitempty"`        // root labels for display
	SourcePatterns []string `json:"source_patterns,omitempty"` // optional suggestions
	Problem        string   `json:"problem,omitempty"`
}

func (GraphAnswer) needs() string { return "checks" }

func (a GraphAnswer) check() error {
	seen := map[string]bool{}
	for _, c := range a.Checks {
		if c.Name == "" || seen[c.Name] {
			return fmt.Errorf("missing or duplicate graph check %q", c.Name)
		}
		seen[c.Name] = true
		if c.Problem == "" && c.Files == nil {
			return fmt.Errorf("no files for graph check %q", c.Name)
		}
		for _, file := range c.Files {
			if !fs.ValidPath(file) || file == "." || strings.ContainsAny(file, "\x00\\") {
				return fmt.Errorf("invalid path %q for graph check %q", file, c.Name)
			}
		}
	}
	return nil
}

// Graph serves one graph request for a driver written in Go.
func Graph(answer func(context.Context, GraphRequest) (GraphAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "graph", answer) })
}
