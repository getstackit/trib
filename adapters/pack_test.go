package adapters_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/depot"
)

// Exercise every shipped planner as an executable. Stand in for the tool
// so even workers without that ecosystem can check cold, warm and failed runs.
type packFixture struct {
	tool, command, env, subtree string
	manifests                   []string
	probe                       string
}

var packs = map[string]packFixture{
	"go": {
		tool: "go", command: "go test ./...", env: "GOMODCACHE", subtree: "cache/download",
		manifests: []string{"go.mod", "go.sum"},
		probe: `if [ "$1" = env ]; then
   printf '{"GOVERSION":"go1.27.%s","GOMODCACHE":"unused","GOPROXY":"https://proxy.golang.org,direct"}\n' "$REVISION"
   exit
  fi`,
	},
	"node": {
		tool: "node", command: "node check.js", env: "NODE_COMPILE_CACHE", subtree: ".",
		manifests: []string{"package.json"},
		probe:     `if [ "$1" = --version ]; then echo "v24.1.$REVISION"; exit; fi`,
	},
}

func TestPackContract(t *testing.T) {
	paths, err := filepath.Glob("trib-pack-*")
	if err != nil || len(paths) == 0 {
		t.Fatalf("find packs: %v %v", paths, err)
	}
	for name := range packs {
		if !slices.Contains(paths, "trib-pack-"+name) {
			t.Errorf("missing pack %s", name)
		}
	}
	for _, program := range paths {
		name := strings.TrimPrefix(program, "trib-pack-")
		t.Run(name, func(t *testing.T) {
			fixture, ok := packs[name]
			if !ok {
				t.Fatal("add a behavioral fixture for " + program)
			}
			bin := t.TempDir()
			cmd := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(bin, program), "./"+program)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("build %s: %v %s", program, err, out)
			}
			fixture.check(t, bin, name)
		})
	}
}

func (p packFixture) check(t *testing.T, bin, name string) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("NODE_DISABLE_COMPILE_CACHE", "")
	t.Setenv(p.env, "")
	if err := os.Unsetenv(p.env); err != nil {
		t.Fatal(err)
	}
	for _, manifest := range p.manifests {
		if err := os.WriteFile(manifest, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Record what the command actually saw, independently of the worker's report.
	tool := fmt.Sprintf(`#!/bin/sh
set -eu
test -z "${TRIB_DEPOT:-}${TRIB_DEPOT_TOKEN:-}${TRIB_DEPOT_PASSWORD:-}${TRIB_DEPOT_REPORT:-}" || exit 80
%s
root=${%s:-}
if [ -z "$root" ]; then
 echo plain >>runs
elif [ "$root" = mine ]; then
 echo mine >>runs
else
 file="$root/%s/marker"
 if [ -f "$file" ]; then
  cat "$file" >>runs
 else
  mkdir -p "$(dirname "$file")"
  echo cold >>runs
  echo "warm-$REVISION" >"$file"
 fi
fi
exit "$RESULT"
`, p.probe, p.env, p.subtree)
	if err := os.WriteFile(filepath.Join(bin, p.tool), []byte(tool), 0700); err != nil {
		t.Fatal(err)
	}
	programs := depot.Programs([]string{name})
	if len(programs) != 1 {
		t.Fatal(programs)
	}
	endpoint := "file://" + t.TempDir()
	run := func(revision, observed, result string, exit int) {
		t.Helper()
		report, err := os.CreateTemp(t.TempDir(), "activity")
		if err != nil {
			t.Fatal(err)
		}
		defer report.Close()
		addr, grant := depot.Access(endpoint, "only the worker should know this password", "project")
		t.Setenv(depot.Address, addr)
		t.Setenv(depot.Token, grant)
		t.Setenv(depot.Password, "private")
		t.Setenv(depot.Report, report.Name())
		t.Setenv("RESULT", fmt.Sprint(exit))
		t.Setenv("REVISION", revision)
		if err := os.WriteFile("runs", nil, 0600); err != nil {
			t.Fatal(err)
		}
		if code := depot.RunCheck(t.Context(), p.command, programs); code != exit {
			t.Fatalf("exit %d, want %d", code, exit)
		}
		if data, err := os.ReadFile("runs"); err != nil || string(data) != observed+"\n" {
			t.Fatalf("observed %q, want one %q: %v", data, observed, err)
		}
		entries := depot.Read(report)
		if result == "" && len(entries) == 0 {
			return
		}
		if len(entries) != 1 || entries[0].Pack != name || entries[0].Result != result || entries[0].Build != 0 {
			t.Fatalf("want %q, got %+v", result, entries)
		}
	}
	run("1", "cold", "miss", 75) // A failed check must not seed the next one.
	run("1", "cold", "miss", 0)
	run("1", "warm-1", "hit", 0)
	run("1", "warm-1", "hit", 75)
	run("2", "cold", "miss", 0)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer bad.Close()
	endpoint = bad.URL
	run("1", "plain", "fallback", 19)
	t.Setenv(p.env, "mine")
	run("1", "mine", "", 0)
}
