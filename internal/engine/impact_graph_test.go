package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestImpactGoGraph(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", `checks:
  direct: go test ./app
  wrapped: {run: ./run-tests, files: [app, lib, go.mod]}
  all: go test ./...
  shell: go test ./app && echo done
stages: [{name: fast, checks: [direct, wrapped, all, shell]}]
`)
	a.write("go.mod", "module example.org/repo\n")
	a.write(goRootsFile, `{"wrapped":["./app/..."]}`)
	a.write("app/main.go", `package app; import _ "example.org/repo/lib"`)
	a.write("app/main_test.go", `package app_test; import _ "example.org/repo/helper"`)
	a.write("helper/helper.go", `package helper`)
	a.write("lib/lib.go", `package lib; import _ "example.org/repo/base"`)
	a.write("base/base.go", `package base`)
	a.write("lib/lib_test.go", `package lib_test; import _ "example.org/repo/unrelated"`)
	a.write("unrelated/x.go", `package unrelated`)
	a.git("commit", "-qm", "base")
	a, _ = shareFixture(t, a)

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
	a.write(goRootsFile, "broken")
	p, err := a.ImpactWithGraph(t.Context(), "main", nil)
	if err != nil || p.Graph.Problem == "" || len(p.Checks) != 4 {
		t.Fatalf("bad mapping should only disable advice: %+v, %v", p, err)
	}
}

func TestGoGraphLimits(t *testing.T) {
	g, err := parseGoGraph(map[string]string{
		"go.mod":           "module example.org/repo",
		"pkg/lib.go":       `package pkg; import _ "example.org/repo/dep"`,
		"dep/main.go":      "package dep\n//go:embed assets\nvar assets string",
		"dep/main_test.go": `package dep; import _ "example.org/repo/missing"`,
		"testdata/fake.go": "invalid",
	})
	if err != nil {
		t.Fatal(err)
	}
	in, err := g.inputs([]string{"!./dep", "./..."})
	if err != nil || !in.files["dep/main.go"] || in.files["dep/main_test.go"] {
		t.Fatalf("excluded root still imported: %+v, %v", in, err)
	}
	if len(in.outside([]string{"dep/assets/data.go"}, map[string]bool{"dep/assets/data.go": true})) != 0 ||
		len(in.outside([]string{"old/gone.go"}, nil)) != 0 {
		t.Fatal("suggested excluding embedded or deleted sources")
	}
	for _, p := range []string{"./dep", "./missing", "../escape", "./pkg/.../sub", "!./..."} {
		if _, err := g.inputs([]string{p}); err == nil {
			t.Errorf("accepted incomplete graph for %q", p)
		}
	}
	for _, cmd := range []string{"go test -run ./pkg", "go test ./pkg;", "go test ./pkg\ngo test ./dep", "go test ./pkg/$DIR", "go test ./pkg/*.go"} {
		if got := g.targets("test", cmd); len(got) > 0 {
			t.Errorf("guessed packages for %q: %v", cmd, got)
		}
	}
}
