package main

import (
	"encoding/json"
	"github.com/getstackit/trib/adapter"
	"os"
	"path/filepath"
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
	check("go test ./...", 0)
	write("go.sum", "example.org/dep v1.0.0 h1:fixture")
	check("true", 0)
	check("go test ./...", 1)
	if err := os.MkdirAll("modules/cache/download", 0700); err != nil {
		t.Fatal(err)
	}
	check("go test ./...", 0)
}

func TestCompilerCache(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("GOCACHE", "")
	if err := os.Unsetenv("GOCACHE"); err != nil {
		t.Fatal(err)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	build := filepath.Join(cache, "go-build")
	env := goEnv{GOVERSION: "go1.27.5", GOMODCACHE: "modules", GOPROXY: "https://proxy.golang.org,direct", GOCACHE: build, CGO_ENABLED: "0", GOOS: "linux", GOARCH: "amd64"}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/pkg")
	data, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	write("go", "#!/bin/sh\necho '"+string(data)+"'\n")
	for _, sum := range []bool{false, true} {
		if sum {
			write("go.sum", "")
		}
		a, err := plan(t.Context(), adapter.PackRequest{Run: "go build ./..."})
		if err != nil || len(a.Caches) != 1 || a.Caches[0].Env != "GOCACHE" {
			t.Fatalf("without downloads: %+v %v", a, err)
		}
	}
	write("go.sum", "example.org/dep v1.0.0 h1:fixture")
	for _, command := range []string{"go build", "go build ./...", "go build -buildvcs=false -trimpath ./cmd/tool"} {
		a, err := plan(t.Context(), adapter.PackRequest{Run: command})
		if err != nil || len(a.Caches) != 2 {
			t.Fatalf("%s: %+v %v", command, a, err)
		}
		if c := a.Caches[1]; c.Env != "GOCACHE" || c.Path != "." || c.Key != "compiler-v1-go1.27.5-linux-amd64" || !c.Incremental {
			t.Fatalf("%+v", c)
		}
	}
	for _, command := range []string{"go test ./...", "go vet ./...", "go build . && go test ./...", "go build .\ngo test", "go build -toolexec=wrapper", "go build $(echo .)"} {
		if env.coldBuild(command) {
			t.Errorf("shared %s", command)
		}
	}
	for _, change := range []func(*goEnv){
		func(e *goEnv) { e.CGO_ENABLED = "1" },
		func(e *goEnv) { e.GOCACHEPROG = "custom" },
		func(e *goEnv) { e.GOCACHE = "mine" },
		func(e *goEnv) { e.GOFLAGS = "-toolexec=wrapper" },
		func(e *goEnv) { e.GOEXPERIMENT = "other" },
	} {
		other := env
		change(&other)
		if other.coldBuild("go build .") {
			t.Errorf("overrode %+v", other)
		}
	}
	if err := os.MkdirAll(build, 0700); err != nil {
		t.Fatal(err)
	}
	if env.coldBuild("go build .") {
		t.Fatal("replaced native cache")
	}
}
