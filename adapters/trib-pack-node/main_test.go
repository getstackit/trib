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
	t.Setenv("NODE_DISABLE_COMPILE_CACHE", "")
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
	write("node", "#!/bin/sh\necho 'v24.1.0'\n")
	check("npm test", 0)
	write("package.json", "{}")
	check("true", 0)
	check("npm test", 1)
	write("node", "#!/bin/sh\necho v20.0.0\n")
	check("npm test", 0)
}
