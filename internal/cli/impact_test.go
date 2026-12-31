package cli

import (
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/engine"
)

func TestWriteImpact(t *testing.T) {
	p := &engine.ImpactPreview{
		Stage: "fast", Target: "main", Base: "abcdef123", Files: []string{"one"},
		Checks: []engine.ImpactCheck{
			{Name: "build", Affected: true, TypicalSeconds: 7},
			{Name: "style", Reuse: "local"},
		},
		AtRisk:     []engine.QueueImpact{{Branch: "other", Checks: []string{"compile", "test"}}},
		Uncompared: 2,
		Approval:   []string{"one"}, Overlaps: []engine.ConflictComparison{
			{Branch: "topic", State: "waiting", Shared: []string{"one"}},
		},
	}
	var out strings.Builder
	if err := writeImpact(&out, p); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1 committed and staged file against main", "topic (waiting)", "Needs review", "local pass", "inputs changed", "about 7s", "1 of 2 checks affected, 1 with evidence", "Queued other could lose passes for compile, test", "Could not compare passes for 2 queued requests"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	p.Planned = true
	out.Reset()
	if err := writeImpact(&out, p); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "style") || !strings.Contains(out.String(), "1 planned file against main") {
		t.Fatal(out.String())
	}
}

func TestWriteImpactGraph(t *testing.T) {
	p := &engine.ImpactPreview{Graph: &engine.GraphAdvice{Driver: "team", Checks: []engine.GraphCheck{
		{Name: "api", Packages: []string{"./api"}, Outside: []string{"web/ui.go"}},
		{Name: "web", Packages: []string{"./web"}, Missing: []string{"lib/core.go"}},
		{Name: "broken", Problem: "unresolved import"},
	}}}
	var out strings.Builder
	if err := writeImpact(&out, p); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"from team", "advice only", "./api", "web/ui.go", "omit", "lib/core.go", "unresolved import", "-json"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
}

func TestWritePartialGraph(t *testing.T) {
	var out strings.Builder
	writeGraph(&out, &engine.GraphAdvice{Drivers: []string{"go", "schema"}, Problem: "schema unavailable", Checks: []engine.GraphCheck{
		{Name: "compile", Missing: []string{"lib/client.go"}},
	}})
	for _, want := range []string{"from go, schema", "schema unavailable", "Partial graph", "lib/client.go"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
}
