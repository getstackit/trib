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

// Exercise Go's own cache validation with a real compiler. Library packages
// with no standard imports keep the cold build small even on a clean worker.
func TestGoCompilerAcrossCommits(t *testing.T) {
	bin := t.TempDir()
	program := filepath.Join(bin, "trib-pack-go")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", program, "./trib-pack-go").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("TMPDIR", t.TempDir())
	for _, name := range []string{"GOCACHE", "GOCACHEPROG", "GOFLAGS", "GOEXPERIMENT", "GOPRIVATE", "GONOSUMDB", "GONOPROXY", depot.PreviousToken, depot.Password} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOENV", "off")
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "https://proxy.golang.org,direct")
	t.Setenv("GOMODCACHE", t.TempDir())
	for _, name := range []string{"lib", ".git"} {
		if err := os.Mkdir(name, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, src string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/project\n\ngo 1.23\n")
	write("go.sum", "")
	write("use.go", "package use\nimport \"example.org/project/lib\"\nvar N int = lib.N\n")
	addr := "file://" + t.TempDir()
	grant := func(commit string) string { _, token := depot.Access(addr, "", commit); return token }
	run := func(commit, src string, want int) depot.Activity {
		t.Helper()
		write("lib/lib.go", "package lib\nconst N = "+src+"\n")
		report, err := os.CreateTemp(t.TempDir(), "report")
		if err != nil {
			t.Fatal(err)
		}
		defer report.Close()
		t.Setenv(depot.Address, addr)
		t.Setenv(depot.Report, report.Name())
		t.Setenv(depot.Token, grant("build/"+commit))
		t.Setenv(depot.PackToken, grant("pack/"+commit))
		if commit != "first" {
			t.Setenv(depot.PreviousToken, grant("pack/first"))
		}
		if got := depot.RunCheck(t.Context(), "go build -buildvcs=false -trimpath ./...", []string{program}); got != want {
			t.Fatalf("%s exit %d, want %d", commit, got, want)
		}
		activity := depot.Read(report)
		if len(activity) != 1 || activity[0].Pack != "go" || !activity[0].Incremental {
			t.Fatalf("%s: %+v", commit, activity)
		}
		return activity[0]
	}
	if got := run("first", "1", 0); got.Result != "miss" || got.Bytes == 0 {
		t.Fatal(got)
	}
	if got := run("second", "2", 0); !got.Local {
		t.Fatal(got)
	}
	if err := os.Rename(".git", "old-checkout"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(".git", 0700); err != nil {
		t.Fatal(err)
	}
	// A stale compiler result for the importing package would hide this error.
	if got := run("broken", "\"string\"", 1); !got.Previous || got.Local {
		t.Fatal(got)
	}
	if got := run("fixed", "3", 0); !got.Previous || got.Result != "hit" {
		t.Fatal(got)
	}
}
