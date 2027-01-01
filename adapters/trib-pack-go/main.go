// Command trib-pack-go shares module downloads and pure Go compiler entries.
package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/getstackit/trib/adapter"
)

func main() { adapter.Pack(plan) }

func plan(ctx context.Context, q adapter.PackRequest) (adapter.PackAnswer, error) {
	answer := adapter.PackAnswer{Caches: []adapter.PackCache{}}
	args := strings.Fields(q.Run)
	if len(args) < 2 || args[0] != "go" {
		return answer, nil
	}
	switch args[1] {
	case "test", "build", "vet", "list":
	default:
		return answer, nil
	}
	if f, err := os.Lstat("go.mod"); err != nil || !f.Mode().IsRegular() {
		return answer, nil
	}
	// A module with no downloads may have no go.sum or an empty one.
	// It can still reuse compiled packages.
	sum, err := os.Lstat("go.sum")
	if err != nil && !os.IsNotExist(err) || err == nil && !sum.Mode().IsRegular() {
		return answer, nil
	}
	downloads := sum != nil && sum.Size() > 0
	if !downloads && args[1] != "build" {
		return answer, nil
	}
	if _, err := os.Stat("vendor"); err == nil {
		return answer, nil
	}
	cmd := exec.CommandContext(ctx, "go", "env", "-json", "GOVERSION", "GOMODCACHE", "GOPRIVATE", "GONOPROXY", "GONOSUMDB", "GOPROXY", "GOWORK",
		"GOCACHE", "GOCACHEPROG", "CGO_ENABLED", "GOOS", "GOARCH", "GOFLAGS", "GOEXPERIMENT")
	data, err := cmd.Output()
	var env goEnv
	if err != nil || json.Unmarshal(data, &env) != nil || env.GOVERSION == "" || env.GOPRIVATE != "" || env.GONOPROXY != "" || env.GONOSUMDB != "" || env.GOPROXY != "https://proxy.golang.org,direct" || env.GOWORK != "" && env.GOWORK != "off" {
		return answer, nil
	}
	// Never replace a warm module or compiler cache just to use Depot.
	if _, err := os.Stat(filepath.Join(env.GOMODCACHE, "cache", "download")); downloads && os.IsNotExist(err) {
		answer.Caches = append(answer.Caches, adapter.PackCache{Incremental: true, Env: "GOMODCACHE", Path: "cache/download", Key: "modules-v1-" + env.GOVERSION})
	}
	if env.coldBuild(q.Run) {
		key := strings.Join([]string{"compiler-v1", env.GOVERSION, env.GOOS, env.GOARCH}, "-")
		answer.Caches = append(answer.Caches, adapter.PackCache{Incremental: true, Env: "GOCACHE", Path: ".", Key: key})
	}
	return answer, nil
}

type goEnv struct {
	GOVERSION, GOMODCACHE, GOPRIVATE, GONOPROXY, GONOSUMDB, GOPROXY, GOWORK string
	GOCACHE, GOCACHEPROG, CGO_ENABLED, GOOS, GOARCH, GOFLAGS, GOEXPERIMENT  string
}

// Only a single build can populate this directory. In particular, a shell
// sequence ending in go test could also leave test results here.
var plainBuild = regexp.MustCompile(`^go[ \t]+build([ \t]+(-trimpath|-buildvcs=false|[A-Za-z0-9_./][A-Za-z0-9_./-]*))*[ \t]*$`)

func (e goEnv) coldBuild(command string) bool {
	if !plainBuild.MatchString(command) || e.CGO_ENABLED != "0" || e.GOOS == "" || e.GOARCH == "" || e.GOCACHEPROG != "" || e.GOEXPERIMENT != "" || e.GOFLAGS != "" && e.GOFLAGS != "-trimpath" {
		return false
	}
	if _, set := os.LookupEnv("GOCACHE"); set {
		return false
	}
	cache, err := os.UserCacheDir()
	if err != nil || e.GOCACHE != filepath.Join(cache, "go-build") {
		return false
	}
	_, err = os.Lstat(e.GOCACHE)
	return os.IsNotExist(err)
}
