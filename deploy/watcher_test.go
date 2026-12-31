package deploy

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// The check runs on workers with no credentials or watcher refs of their own.
func TestProductionWatcher(t *testing.T) {
	data, err := os.ReadFile("../trib.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var project struct {
		Checks map[string]any
	}
	if err := yaml.Unmarshal(data, &project); err != nil {
		t.Fatal(err)
	}
	check := project.Checks["production-watcher"].(string)
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
	}
	git("init", "-q")
	version := strings.Repeat("a", 40)
	bin := t.TempDir()
	if err := os.WriteFile(bin+"/curl", []byte("#!/bin/sh\necho "+version+"\n"), 0o755); err != nil { //nolint:gosec // executable test fixture
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, version string
		age           time.Duration
		onlyChecks    bool
		want          int
	}{
		{"missing", version, 0, false, 75},
		{"online", version, time.Minute, false, 0},
		{"deploying", strings.Repeat("b", 40), time.Minute, false, 75},
		{"quiet", version, 4 * time.Minute, false, 1},
		{"only checking", version, time.Minute, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, err := json.Marshal(map[string]any{"version": tc.version, "updated": time.Now().Add(-tc.age), "only_checks": tc.onlyChecks})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(repo+"/report.json", report, 0o600); err != nil {
				t.Fatal(err)
			}
			git("add", "report.json")
			git("-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-qm", "report")
			if tc.name != "missing" {
				git("update-ref", "refs/trib/workers/main", "HEAD")
			}
			cmd := exec.CommandContext(t.Context(), "sh", "-c", check)
			// Production can run a commit older than the check, so nothing in this repository may be needed.
			cmd.Dir = t.TempDir()
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"),
				"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url."+repo+".insteadOf", "GIT_CONFIG_VALUE_0=https://github.com/getstackit/trib.git")
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.want {
				t.Fatalf("want exit %d, got %v: %s", tc.want, err, out)
			}
		})
	}
}
