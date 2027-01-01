package main

import (
	"github.com/getstackit/trib/adapter"
	"os"
	"testing"
)

func TestPlan(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir)

	check := func(run string, n int) {
		t.Helper()
		a, err := plan(t.Context(), adapter.PackRequest{Run: run})
		if err != nil || a.Caches == nil || len(a.Caches) != n || n == 1 && !a.Caches[0].Incremental {
			t.Fatalf("%+v %v", a, err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("go", "#!/bin/sh\necho '{\"GOVERSION\":\"go1.27.5\",\"GOMODCACHE\":\"modules\",\"GOPROXY\":\"https://proxy.golang.org,direct\"}'\n")
	check("go test ./...", 0)
	write("go.mod", "module example.org/pkg")
	write("go.sum", "")
	check("true", 0)
	check("go test ./...", 1)
	if err := os.MkdirAll("modules/cache/download", 0700); err != nil {
		t.Fatal(err)
	}
	check("go test ./...", 0)
}
