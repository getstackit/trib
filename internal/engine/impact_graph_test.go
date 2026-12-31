package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
)

func TestImpactWithoutGraphDriver(t *testing.T) {
	a, _ := twoMachines(t)
	p, err := a.ImpactWithGraph(t.Context(), "main", []string{"lib.go"})
	if err != nil || p.Graph.Driver != "" || !strings.Contains(p.Graph.Problem, "-graph-driver") || len(p.Checks) == 0 {
		t.Fatalf("missing configuration: %+v, %v", p, err)
	}
}

func TestImpactGoGraph(t *testing.T) {
	buildAdapter(t, "trib-graph-go", "trib-graph-go")
	a := newFixture(t)
	a.write("trib.yaml", `adapters: {graph: go}
checks:
  direct: go test ./app
  wrapped: {run: ./run-tests, files: [app, lib, go.mod]}
  all: go test ./...
  shell: go test ./app && echo done
stages: [{name: fast, checks: [direct, wrapped, all, shell]}]
`)
	a.write("go.mod", "module example.org/repo\n")
	a.write("trib.go.json", `{"wrapped":["./app/..."]}`)
	a.write("app/main.go", `package app; import _ "example.org/repo/lib"`)
	a.write("app/main_test.go", `package app_test; import _ "example.org/repo/helper"`)
	a.write("helper/helper.go", `package helper`)
	a.write("lib/lib.go", `package lib; import _ "example.org/repo/base"`)
	a.write("base/base.go", `package base`)
	a.write("lib/lib_test.go", `package lib_test; import _ "example.org/repo/unrelated"`)
	a.write("unrelated/x.go", `package unrelated`)
	a.git("commit", "-qm", "base")
	a, _ = shareFixture(t, a)
	if err := a.CheckAdapter(t.Context(), "graph", "go", "main", ""); err != nil {
		t.Fatal(err)
	}

	preview := func(paths ...string) []GraphCheck {
		t.Helper()
		before := a.git("write-tree")
		plain, err := a.Impact(t.Context(), "main", paths)
		if err != nil {
			t.Fatal(err)
		}
		p, err := a.ImpactWithGraph(t.Context(), "main", paths)
		if err != nil {
			t.Fatal(err)
		}
		g := p.Graph
		p.Graph = nil
		if !reflect.DeepEqual(plain, p) || a.git("write-tree") != before {
			t.Fatal("graph altered the preview or index")
		}
		if g == nil || g.Problem != "" || len(g.Checks) != 3 {
			t.Fatalf("unexpected checks: %+v", g)
		}
		return g.Checks
	}
	for _, file := range []string{"lib/lib_test.go", "unrelated/x.go", "newpkg/new.go"} {
		got := preview(file)
		if !slices.Equal(got[0].Outside, []string{file}) || !slices.Contains(got[0].SourcePatterns, "!lib/*_test.go") ||
			!slices.Equal(got[1].Missing, []string{"base/base.go", "helper/helper.go"}) || len(got[2].Outside) > 0 {
			t.Fatalf("%s: %+v", file, got)
		}
	}
	for _, file := range []string{"base/base.go", "helper/helper.go", "app/new_test.go", "go.mod"} {
		if got := preview(file)[0]; len(got.Outside) > 0 || got.Problem != "" {
			t.Fatalf("%s: %+v", file, got)
		}
	}

	// Staged imports matter even when the working file no longer has them.
	a.write("app/main.go", `package app; import _ "example.org/repo/unrelated"`)
	if err := os.WriteFile(filepath.Join(a.repo.Dir, "app/main.go"), []byte("invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := preview()[1]; !slices.Equal(got.Missing, []string{"helper/helper.go", "unrelated/x.go"}) {
		t.Fatalf("staged graph: %+v", got)
	}
	a.write("trib.go.json", "broken")
	p, err := a.ImpactWithGraph(t.Context(), "main", nil)
	if err != nil || p.Graph.Problem == "" || len(p.Checks) != 4 {
		t.Fatalf("bad mapping should only disable advice: %+v, %v", p, err)
	}
}

func TestImpactGraphDriver(t *testing.T) {
	a := newFixture(t)
	const settings = `checks:
  assets: {run: "build assets", files: [web]}
  app: "build app"
  partial: "build partial"
  unknown: "?"
stages: [{name: fast, checks: [app, assets, partial, unknown]}]
optional: [adapters.graph]
adapters: {graph: team}
`
	a.write("trib.yaml", settings)
	a.write("web/style.css", "old")
	a.write("shared/theme.css", "shared")
	a.write("README", "read")
	a.git("commit", "-qm", "base")
	a, _ = shareFixture(t, a)
	install(t, "trib-graph-team", `#!/bin/sh
cat > request.json
echo '{"checks":[
 {"name":"assets","files":["web/style.css","shared/theme.css"]},
 {"name":"app","packages":["client"],"files":["web/style.css"],"source_patterns":["web/*.css"],"covers_changes":true},
 {"name":"partial","files":["web/style.css"]},
 {"name":"unknown","problem":"no matching project"}
]}'
`)
	request := func() adapter.GraphRequest {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(a.repo.Dir, "request.json"))
		if err != nil {
			t.Fatal(err)
		}
		var q adapter.GraphRequest
		if err := json.Unmarshal(data, &q); err != nil {
			t.Fatal(err)
		}
		return q
	}
	plain, err := a.Impact(t.Context(), "main", []string{"README"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a.repo.Dir, "request.json")); !os.IsNotExist(err) {
		t.Fatal("ran graph driver on an ordinary impact")
	}
	p, err := a.ImpactWithGraph(t.Context(), "main", []string{"README"})
	if err != nil {
		t.Fatal(err)
	}
	g := p.Graph
	p.Graph = nil
	if !reflect.DeepEqual(plain, p) || g.Driver != "team" || len(g.Checks) != 4 ||
		!slices.Equal(g.Checks[0].Outside, []string{"README"}) || !slices.Equal(g.Checks[0].SourcePatterns, []string{"web/*.css"}) ||
		!slices.Equal(g.Checks[1].Missing, []string{"shared/theme.css"}) || len(g.Checks[2].Outside) > 0 || g.Checks[3].Problem == "" {
		t.Fatalf("advice: %+v", g)
	}
	q := request()
	if q.Version != adapter.Version || q.Ask != "graph" || !q.Planned || !slices.Equal(q.Files, []string{"README"}) || q.Tree != a.git("rev-parse", "HEAD^{tree}") || len(q.Checks) != 4 || q.Checks[0].Run != "build app" {
		t.Fatalf("planned: %+v", q)
	}
	a.write("trib.yaml", strings.Replace(settings, "graph: team", "graph: other", 1))
	a.write("web/style.css", "new")
	before := a.git("write-tree")
	p, err = a.ImpactWithGraph(t.Context(), "main", nil)
	if err != nil || p.Graph.Driver != "team" || p.Graph.Problem != "" {
		t.Fatalf("staged adapter: %+v, %v", p, err)
	}
	if q := request(); q.Tree != before || q.Planned || !slices.Contains(q.Files, "web/style.css") || a.git("write-tree") != before {
		t.Fatalf("staged: %+v", q)
	}
	install(t, "trib-graph-other", adapterThat("graph", `{"checks":[{"name":"assets","files":["web/style.css"]}]}`, ""))
	p, err = a.ImpactWithDriver(t.Context(), "main", nil, "other")
	if err != nil || p.Graph.Driver != "other" || len(p.Graph.Checks) != 1 || len(p.Graph.Checks[0].Missing) > 0 {
		t.Fatalf("override: %+v, %v", p, err)
	}
	if err := a.CheckAdapter(t.Context(), "graph", "other", "main", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ImpactWithDriver(t.Context(), "main", nil, "../other"); err == nil {
		t.Fatal("accepted driver path")
	}
	for name, answer := range map[string]string{
		"unmatched": `{"checks":[{"name":"other","files":[]}]}`,
		"missing":   `{"checks":[{"name":"app"}]}`,
		"duplicate": `{"checks":[{"name":"app","files":[]},{"name":"app","files":[]}]}`,
		"outside":   `{"checks":[{"name":"app","files":["../x"]}]}`,
		"invalid":   `not JSON`,
		"absent":    "",
	} {
		if answer != "" {
			install(t, "trib-graph-"+name, adapterThat("graph", answer, ""))
		}
		p, err := a.ImpactWithDriver(t.Context(), "main", nil, name)
		if err != nil || p.Graph.Problem == "" || len(p.Graph.Checks) > 0 || len(p.Checks) != 4 {
			t.Errorf("%s should only lose advice: %+v, %v", name, p, err)
		}
	}
}

func TestImpactGraphEdges(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", `checks:
  web: {run: make, files: [app, gen]}
  all: make
stages: [{name: fast, checks: [web, all]}]
`)
	for _, file := range []string{"app", "gen", "schema", "other"} {
		a.write(file, "base")
	}
	a.git("commit", "-qm", "base")
	a, _ = shareFixture(t, a)
	install(t, "trib-graph-paths", `#!/bin/sh
case $(cat) in
*'"supports_nodes":true'*) ;;
*) exit 1 ;;
esac
echo '{"checks":[{"name":"web","files":["app"],"source_patterns":["app"]},{"name":"all","files":["app"],"covers_changes":true}],
 "nodes":[{"path":"gen","depends_on":["app","schema"]},{"path":"app","depends_on":["gen","gen"]},{"path":"unused","depends_on":["other"]}]}'
`)
	for _, file := range []string{"schema", "other"} {
		p, err := a.ImpactWithDriver(t.Context(), "main", []string{file}, "paths")
		if err != nil || len(p.Graph.Checks) != 2 {
			t.Fatalf("graph: %+v %v", p, err)
		}
		web, all := p.Graph.Checks[0], p.Graph.Checks[1]
		if !slices.Equal(web.Transitive, []string{"gen", "schema"}) || !slices.Equal(web.Missing, []string{"schema"}) || len(web.SourcePatterns) > 0 || (len(all.Outside) > 0) != (file == "other") {
			t.Fatalf("%s: %+v", file, p.Graph)
		}
	}
}

func TestImpactAcrossGraphDrivers(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", `adapters: {graph: [backend, frontend, schema]}
checks:
  server: {run: make server, files: [gen]}
  ui: {run: make ui, files: [gen]}
  both: make all
stages: [{name: fast, checks: [server, ui, both]}]
`)
	for _, file := range []string{"gen/user.go", "gen/user.ts", "schema/user.proto", "schema/base.proto", "other", "tool"} {
		a.write(file, "base")
	}
	a.git("commit", "-qm", "base")
	a, _ = shareFixture(t, a)
	install(t, "trib-graph-backend", adapterThat("graph", `{"checks":[
 {"name":"server","files":["gen/user.go"]},
 {"name":"both","files":["gen/user.go"],"covers_changes":true,"source_patterns":["gen/*.go"]}
]}`, ""))
	install(t, "trib-graph-frontend", adapterThat("graph", `{
 "checks":[{"name":"ui","files":["gen/user.ts"]},{"name":"both","files":["gen/user.ts"],"covers_changes":true}],
 "nodes":[{"path":"gen/user.ts","depends_on":["tool"]}]
}`, ""))
	install(t, "trib-graph-schema", adapterThat("graph", `{
 "checks":[{"name":"both","files":[],"covers_changes":true}],
 "nodes":[{"path":"gen/user.ts","depends_on":["schema/user.proto"]},
          {"path":"gen/user.go","depends_on":["schema/user.proto"]},
          {"path":"schema/user.proto","depends_on":["schema/base.proto"]}]
}`, ""))
	preview := func(path, drivers string) *GraphAdvice {
		t.Helper()
		var p *ImpactPreview
		var err error
		if drivers == "" {
			p, err = a.ImpactWithGraph(t.Context(), "main", []string{path})
		} else {
			p, err = a.ImpactWithDriver(t.Context(), "main", []string{path}, drivers)
		}
		if err != nil || len(p.Graph.Checks) != 3 {
			t.Fatalf("preview: %+v, %v", p, err)
		}
		return p.Graph
	}
	g := preview("schema/base.proto", "")
	if g.Problem != "" || !slices.Equal(g.Drivers, []string{"backend", "frontend", "schema"}) ||
		!slices.Equal(g.Checks[0].Missing, []string{"schema/base.proto", "schema/user.proto"}) ||
		!slices.Equal(g.Checks[1].Missing, []string{"schema/base.proto", "schema/user.proto", "tool"}) ||
		!slices.Equal(g.Checks[2].Transitive, g.Checks[1].Missing) || len(g.Checks[2].SourcePatterns) > 0 || len(g.Checks[2].Outside) > 0 {
		t.Fatalf("failed to compose dependencies: %+v", g)
	}
	if h := preview("schema/base.proto", "schema,frontend,backend"); !reflect.DeepEqual(h.Checks, g.Checks) {
		t.Fatalf("driver order changed dependencies: %+v", h)
	}
	if h := preview("other", ""); !slices.Equal(h.Checks[2].Outside, []string{"other"}) {
		t.Fatalf("full coverage: %+v", h)
	}
	install(t, "trib-graph-onlyedges", adapterThat("graph", `{"checks":[],"nodes":[{"path":"gen/user.go","depends_on":["tool"]}]}`, ""))
	if h := preview("other", "frontend,backend,onlyedges"); len(h.Checks[2].Outside) > 0 || !slices.Equal(h.Checks[0].Missing, []string{"tool"}) {
		t.Fatalf("driver supplying only nodes: %+v", h)
	}
	if h := preview("other", "frontend,backend,schema,missing"); len(h.Checks[2].Outside) > 0 || !strings.Contains(h.Problem, "missing") || !slices.Equal(h.Checks[0].Missing, g.Checks[0].Missing) {
		t.Fatalf("unavailable driver: %+v", h)
	}
	for _, bad := range []string{"backend,backend", "frontend,../bad", "backend,"} {
		if _, err := a.ImpactWithDriver(t.Context(), "main", nil, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
