package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}
func TestLauncher(t *testing.T) {
	root := t.TempDir()
	repo, other := filepath.Join(root, "repo"), filepath.Join(root, "other")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", repo)
	commit := func() {
		git("-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-qm", "base", "--allow-empty")
	}
	commit()
	version := git("-C", repo, "rev-parse", "HEAD")
	git("-C", repo, "worktree", "add", "-q", "--detach", other)
	goCache, err := exec.Command("go", "env", "GOCACHE").Output()
	must(t, err)
	t.Setenv("GOCACHE", strings.TrimSpace(string(goCache)))
	t.Setenv("XDG_CACHE_HOME", root)
	t.Setenv("CLAUDE_CODE_REMOTE", "")
	launcher, err := filepath.Abs("../../../script/trib")
	must(t, err)
	realGo, err := exec.LookPath("go")
	must(t, err)
	t.Setenv("REAL_GO", realGo)
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	// Use the real compiler for the bootstrap but stub the expensive archived build.
	must(t, os.WriteFile(filepath.Join(root, "go"), []byte(`#!/bin/sh
set -eu
if [ "$1" = env ]; then echo "$XDG_CACHE_HOME/go-build"; exit; fi
if [ "$2" != -trimpath ]; then exec "$REAL_GO" "$@"; fi
echo build >> "$XDG_CACHE_HOME/builds"
printf '#!/bin/sh\nexec test-adapter "$@"\n' > "$4/trib"
printf '#!/bin/sh\necho "$*"\n' > "$4/test-adapter"
chmod +x "$4"/*
`), 0755))
	cache := filepath.Join(root, "trib")
	old := filepath.Join(cache, "bin", strings.Repeat("a", 40))
	must(t, os.MkdirAll(old, 0700))
	must(t, os.Chtimes(old, time.Unix(1, 0), time.Unix(1, 0)))
	calls := make(chan string, 2)
	for _, wd := range []string{repo, other} {
		go func() {
			cmd := exec.Command(launcher, "hello", "world")
			cmd.Dir = wd
			out, err := cmd.CombinedOutput()
			if err != nil {
				calls <- err.Error() + string(out)
				return
			}
			calls <- string(out)
		}()
	}
	for range 2 {
		if out := <-calls; out != "hello world\n" {
			t.Error(out)
		}
	}
	bins, err := filepath.Glob(filepath.Join(cache, "launcher-*"))
	must(t, err)
	if len(bins) != 1 {
		t.Fatalf("expected one launcher, got %v", bins)
	}
	bin := bins[0]
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old cache still present")
	}
	if got := read(t, filepath.Join(root, "builds")); got != "build\n" {
		t.Fatal(got)
	}
	git("-C", repo, "tag", "confidence/fast")
	commit()
	git("-C", repo, "config", "--local", "trib.goCacheGiB", "15")
	artifacts := filepath.Join(root, "go-build")
	must(t, os.MkdirAll(artifacts, 0700))
	must(t, os.WriteFile(filepath.Join(artifacts, "README"), []byte("This directory holds cached build artifacts from the Go build system."), 0600))
	cmd := exec.Command(launcher, "run")
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	read(t, filepath.Join(artifacts, ".trib-trim"))
	if got := read(t, filepath.Join(root, "builds")); got != "build\n" {
		t.Fatal("ignored confidence/fast")
	}
	cli := filepath.Join(cache, "bin", version, "trib")
	must(t, os.WriteFile(cli, []byte("#!/bin/sh\nexit 75\n"), 0755))
	cmd = exec.Command(launcher, "status")
	cmd.Dir = repo
	if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != 75 {
		t.Fatalf("lost retry exit status: %v", err)
	}
	must(t, os.WriteFile(cli, []byte("#!/bin/sh\necho \"$*\" >> \"$XDG_CACHE_HOME/calls\"\n"), 0755))
	t.Setenv("CLAUDE_CODE_REMOTE", "true")
	setup := filepath.Join(root, "setup")
	must(t, os.WriteFile(setup, []byte("#!/bin/sh\necho setup >> \"$XDG_CACHE_HOME/calls\"\n"), 0755))
	for _, arg := range []string{"version", "commit", "check", "run"} {
		cmd := exec.Command(bin, cache, setup, arg)
		cmd.Dir = repo
		must(t, cmd.Run())
	}
	if got := read(t, filepath.Join(root, "calls")); got != "guard -run script/trib on\nversion\nsetup\ncommit\nsetup\ncheck\nsetup\nrun\n" {
		t.Fatal(got)
	}
	// These don't wait for the setup.
	for _, arg := range []string{"status", "start"} {
		must(t, os.WriteFile(filepath.Join(root, "calls"), nil, 0600))
		cmd := exec.Command(bin, cache, setup, arg)
		cmd.Dir = repo
		must(t, cmd.Run())
		for end := time.Now().Add(10 * time.Second); !strings.Contains(read(t, filepath.Join(root, "calls")), "setup\n"); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s didn't start the setup", arg)
			}
		}
	}
}

func TestTrim(t *testing.T) {
	root := t.TempDir()
	bucket := filepath.Join(root, "aa")
	must(t, os.Mkdir(bucket, 0700))
	create := func(name string, stamp int64) string {
		path := filepath.Join(bucket, name)
		must(t, os.WriteFile(path, []byte("x"), 0600))
		must(t, os.Chtimes(path, time.Unix(stamp, 0), time.Unix(stamp, 0)))
		return path
	}
	base := strings.Repeat("a", 63)
	old, warm, hot := create(base+"1-d", 1), create(base+"2-a", 2), create(base+"3-d", 4)
	other := create("other", 1)
	link := filepath.Join(bucket, base+"a-d")
	must(t, os.Symlink(other, link))
	for i, path := range []string{old, warm} {
		must(t, trim(root, int64(2-2*i), time.Unix(3, 0)))
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal(path)
		}
		if i == 0 {
			read(t, warm)
		}
		read(t, hot)
		read(t, link)
	}
}
