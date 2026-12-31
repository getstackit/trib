package gograph

import "testing"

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
	if in.covers([]string{"dep/assets/data.go"}) || in.covers([]string{"go.mod"}) {
		t.Fatal("assumed coverage for embedded or non-Go inputs")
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
