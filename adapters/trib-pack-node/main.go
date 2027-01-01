// Command trib-pack-node shares V8 compilation artifacts, never project scripts or npm credentials.
package main

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/getstackit/trib/adapter"
)

func main() { adapter.Pack(plan) }

func plan(ctx context.Context, q adapter.PackRequest) (adapter.PackAnswer, error) {
	empty := adapter.PackAnswer{Caches: []adapter.PackCache{}}
	args := strings.Fields(q.Run)
	if len(args) < 2 || os.Getenv("NODE_DISABLE_COMPILE_CACHE") != "" {
		return empty, nil
	}
	switch args[0] {
	case "node", "npm", "pnpm", "yarn":
	default:
		return empty, nil
	}
	if f, err := os.Lstat("package.json"); err != nil || !f.Mode().IsRegular() {
		return empty, nil
	}
	data, err := exec.CommandContext(ctx, "node", "--version").Output()
	version := strings.TrimSpace(string(data))
	fields := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if err != nil || len(fields) != 3 {
		return empty, nil
	}
	major, _ := strconv.Atoi(fields[0])
	minor, _ := strconv.Atoi(fields[1])
	if major < 22 || major == 22 && minor < 8 {
		return empty, nil
	}
	return adapter.PackAnswer{Caches: []adapter.PackCache{{Incremental: true, Env: "NODE_COMPILE_CACHE", Path: ".", Key: "v8-v1-" + version}}}, nil
}
