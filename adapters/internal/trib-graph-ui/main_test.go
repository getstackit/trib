package main

import (
	"slices"
	"testing"

	"github.com/getstackit/trib/adapter"
)

func TestBrowserInputs(t *testing.T) {
	q := adapter.GraphRequest{Checks: []adapter.GraphCheck{{Name: "page"}, {Name: "test-packages"}, {Name: "quickstart"}, {Name: "test"}}, Files: []string{ui + "web/new.ts", ui + "web/main.js", "other.ts"}, Planned: true, SupportsNodes: true}
	names := []string{ui + "web/main.js", ui + "host/site.css", ui + "test/test.mjs", ui + "templates/sign-in.html", ui + "design/testdata/node.js", ui + "web/vendor/diffs.js", ui + "ui.go"}
	a := inputs(q, slices.Clone(names))
	if len(a.Checks) != 3 || len(a.Nodes) != 1 || a.Nodes[0].Path != ui+"web/vendor/diffs.js" || !slices.Contains(a.Nodes[0].DependsOn, ui+"viewer/build.mjs") {
		t.Fatalf("graph: %+v", a)
	}
	page, packages, quick := a.Checks[0], a.Checks[1], a.Checks[2]
	for _, path := range []string{"host/site.css", "web/new.ts", "web/main.js", "test/test.mjs", "design/testdata/node.js"} {
		if !slices.Contains(page.Files, ui+path) || !slices.Contains(packages.Files, ui+path) {
			t.Errorf("missing %s", path)
		}
	}
	if len(page.Files) != 6 || len(packages.Files) != 7 || len(quick.Files) != 5 || slices.Contains(quick.Files, ui+"test/test.mjs") || !slices.Contains(quick.Files, ui+"templates/sign-in.html") {
		t.Fatalf("wrong inputs: %+v", a)
	}
	q.Planned = false
	q.SupportsNodes = false
	b := inputs(q, names)
	if len(b.Nodes) > 0 || !slices.Contains(b.Checks[0].Files, ui+"viewer/build.mjs") || slices.Contains(b.Checks[0].Files, ui+"web/new.ts") {
		t.Fatalf("flat snapshot: %+v", b)
	}
}

func TestGoOnlyPreview(t *testing.T) {
	q := adapter.GraphRequest{Checks: []adapter.GraphCheck{{Name: "test"}}, Files: []string{"internal/config/config_test.go"}}
	a := inputs(q, nil)
	if len(a.Checks) != 1 || !a.Checks[0].CoversChanges || a.Checks[0].Files == nil {
		t.Fatalf("Go coverage: %+v", a)
	}
	q.Files = append(q.Files, ui+"web/new.ts")
	if len(inputs(q, nil).Checks) != 0 {
		t.Fatal("claimed coverage for a mixed edit")
	}
}
