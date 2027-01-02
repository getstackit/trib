// Package deploy has no code of its own, only a test of the script that starts trib in the image.
package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The script starts trib with nothing from the host in the environment, so a setting that isn't
// passed on by name does nothing, and nobody is told.
func TestWatchersGetTheirSettings(t *testing.T) {
	settings := []string{"TRIB_ADAPTER_GITHUB_COMMENT=trib-app", "TRIB_ADAPTER_GITHUB_SUBMIT=approved", "TRIB_ADAPTER_GITHUB_BOT=me", "TRIB_ADAPTER_GITHUB_TOKEN=one", "TRIB_ADAPTER_RAILWAY_TOKEN_STAGING=two", "TRIB_DIRECT_READS=off"}
	for name, how := range map[string][]string{
		"one project":      {"TRIB_REPO=a", "TRIB_DEPLOY_KEY=b"},
		"several projects": {"TRIB_PROJECTS=a=b", "TRIB_WORKERS=:1", "TRIB_WORK_PASSWORD=c", "TRIB_DEPLOYS=a", "TRIB_WORK_POOLS=one two"},
	} {
		t.Run(name, func(t *testing.T) {
			bin, home := t.TempDir(), t.TempDir()
			script, err := filepath.Abs("start")
			if err != nil {
				t.Fatal(err)
			}
			for tool, does := range map[string]string{"trib": `env; echo "$*"`, "git": `mkdir -p repo`} {
				if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\n"+does+"\n"), 0o755); err != nil { //nolint:gosec // it has to run
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), "sh", script, "watch")
			cmd.Dir = home
			cmd.Env = slices.Concat([]string{"PATH=" + bin + ":" + os.Getenv("PATH"), "HOME=" + home, "SECRET=x", "TRIB_FORGE_STATUS=https://trib.example.com"}, how, settings)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatal(err, string(out))
			}
			got := strings.Split(string(out), "\n")
			for _, want := range settings {
				if !slices.Contains(got, want) {
					t.Errorf("trib doesn't get %s", want)
				}
			}
			if !strings.Contains(string(out), " -forge-status https://trib.example.com") {
				t.Error("it doesn't say on the forge how work is doing")
			}
			if slices.Contains(how, "TRIB_DEPLOYS=a") != strings.Contains(string(out), " -deploys a ") {
				t.Error("it doesn't say which project gets what deploys")
			}
			if slices.Contains(how, "TRIB_WORK_POOLS=one two") != slices.Contains(got, "TRIB_WORK_POOLS=one two") {
				t.Error("the watcher didn't get the pools intact")
			}
			if slices.Contains(got, "SECRET=x") {
				t.Error("trib gets what isn't meant for it")
			}
		})
	}
}

func TestHostGetsPrivateWorkersAndDeploymentSettings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "trib"), []byte("#!/bin/sh\nenv\necho \"$*\"\n"), 0o755); err != nil { //nolint:gosec // it has to run
		t.Fatal(err)
	}
	settings := []string{"TRIB_WORK_PASSWORD=pool", "TRIB_ADAPTER_RAILWAY_WORKER=Worker", "TRIB_ADAPTER_RAILWAY_TOKEN=production", "TRIB_ADAPTER_RAILWAY_SERVICES=api web",
		"TRIB_ADAPTER_RAILWAY_TOKEN_STAGING=staging", "TRIB_ADAPTER_RAILWAY_SERVICES_STAGING=api"}
	cmd := exec.CommandContext(t.Context(), "sh", "start", "host")
	cmd.Env = append([]string{"PATH=" + dir + ":" + os.Getenv("PATH"), "HOME=" + dir, "TRIB_PASSWORD=page", "TRIB_WORKERS=:7338", "TRIB_SCALE=0-4",
		"TRIB_DEPLOYS=https://example.invalid/shop.git", "TRIB_ADAPTER_RAILWAY_OTHER=private"}, settings...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	for _, want := range settings {
		if !slices.Contains(strings.Split(string(out), "\n"), want) {
			t.Error("missing", want)
		}
	}
	if strings.Contains(string(out), "OTHER=private") || !strings.Contains(string(out), "host -connect github -dir /data -addr 0.0.0.0:8080 -workers :7338 -share TRIB_ADAPTER_GITHUB_ -deploys https://example.invalid/shop.git -scale 0-4 -scale-with railway") {
		t.Error(string(out))
	}
}

func TestWorkerLFSCheckout(t *testing.T) {
	script, err := filepath.Abs("start")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", "0"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "trib"), []byte("#!/bin/sh\nenv\n"), 0o755); err != nil { //nolint:gosec // it has to run
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "sh", script, "work")
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "HOME=" + dir, "TRIB_WATCHER=http://watcher", "SECRET=x"}
		want := "1"
		if value != "" {
			cmd.Env = append(cmd.Env, "GIT_LFS_SKIP_SMUDGE="+value)
			want = value
		}
		out, err := cmd.CombinedOutput()
		if err != nil || !slices.Contains(strings.Split(string(out), "\n"), "GIT_LFS_SKIP_SMUDGE="+want) || strings.Contains(string(out), "SECRET=x") {
			t.Fatalf("setting %q: %v, %s", value, err, out)
		}
	}
}

func TestPagesThatAnyoneCanLookAt(t *testing.T) {
	script, err := filepath.Abs("start")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		how  []string
		want string
	}{
		{[]string{"TRIB_PROJECTS=a=b c=d", "TRIB_PUBLIC=a c"}, " -people github -public a c\n"},
		{[]string{"TRIB_PROJECTS=a=b c=d"}, " -people github\n"},
		{[]string{"TRIB_REPO=a", "TRIB_DEPLOY_KEY=b", "TRIB_PUBLIC=yes"}, " -people github -public\n"},
		{[]string{"TRIB_REPO=a", "TRIB_DEPLOY_KEY=b", "TRIB_PUBLIC=no"}, " -people github\n"},
	} {
		dir := t.TempDir()
		for tool, does := range map[string]string{"trib": `echo "$*"`, "git": `mkdir -p repo`} {
			if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+does+"\n"), 0o755); err != nil { //nolint:gosec // it has to run
				t.Fatal(err)
			}
		}
		cmd := exec.CommandContext(t.Context(), "sh", script, "serve")
		cmd.Dir = dir
		cmd.Env = append([]string{"PATH=" + dir + ":" + os.Getenv("PATH"), "HOME=" + dir, "TRIB_PASSWORD=page", "TRIB_PEOPLE=github"}, tt.how...)
		if out, err := cmd.CombinedOutput(); err != nil || !strings.HasSuffix(string(out), tt.want) {
			t.Errorf("%q: %v %s", tt.how, err, out)
		}
	}
}
