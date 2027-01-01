// Command trib-pack-go shares the Go module proxy's download directory.
package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/getstackit/trib/adapter"
)

func main() { adapter.Pack(plan) }

func plan(ctx context.Context, q adapter.PackRequest) (adapter.PackAnswer, error) {
	empty := adapter.PackAnswer{Caches: []adapter.PackCache{}}
	args := strings.Fields(q.Run)
	if len(args) < 2 || args[0] != "go" {
		return empty, nil
	}
	switch args[1] {
	case "test", "build", "vet", "list":
	default:
		return empty, nil
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		if f, err := os.Lstat(name); err != nil || !f.Mode().IsRegular() {
			return empty, nil
		}
	}
	if _, err := os.Stat("vendor"); err == nil {
		return empty, nil
	}
	cmd := exec.CommandContext(ctx, "go", "env", "-json", "GOVERSION", "GOMODCACHE", "GOPRIVATE", "GONOPROXY", "GONOSUMDB", "GOPROXY", "GOWORK")
	data, err := cmd.Output()
	var env struct{ GOVERSION, GOMODCACHE, GOPRIVATE, GONOPROXY, GONOSUMDB, GOPROXY, GOWORK string }
	if err != nil || json.Unmarshal(data, &env) != nil || env.GOVERSION == "" || env.GOPRIVATE != "" || env.GONOPROXY != "" || env.GONOSUMDB != "" || env.GOPROXY != "https://proxy.golang.org,direct" || env.GOWORK != "" && env.GOWORK != "off" {
		return empty, nil
	}
	// Prefer a warm worker image to an empty per-check directory.
	if _, err := os.Stat(filepath.Join(env.GOMODCACHE, "cache", "download")); !os.IsNotExist(err) {
		return empty, nil
	}
	return adapter.PackAnswer{Caches: []adapter.PackCache{{Incremental: true, Env: "GOMODCACHE", Path: "cache/download", Key: "modules-v1-" + env.GOVERSION}}}, nil
}
