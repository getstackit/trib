package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalInit(t *testing.T) {
	g := newGuarded(t, "")
	g.git(g.dir, "rm", "trib.yaml")
	g.write(filepath.Join(g.dir, "Makefile"), "test:\n\tgrep -q good main.go\n")
	g.git(g.dir, "add", ".")
	g.git(g.dir, "commit", "-qm", "Use make")
	g.git(g.dir, "push", "-q", "origin", "main")
	other := filepath.Join(filepath.Dir(g.dir), "other")
	g.git(g.dir, "worktree", "add", "-qb", "topic", other)
	trib := func(dir string, pass bool, args ...string) string {
		t.Helper()
		cmd := exec.Command(g.Program, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if (err == nil) != pass {
			t.Fatalf("trib %v: %v\n%s", args, err, out)
		}
		return string(out)
	}

	path := filepath.Join(g.dir, ".git", "trib", "trib.yaml")
	trib(other, false, "init", "-local", "-shared")
	if out := trib(other, true, "init", "-local", "-dry-run"); !strings.Contains(out, "make test") {
		t.Fatal(out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("after preview: %v", err)
	}
	trib(other, true, "init", "-local")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "make test") {
		t.Fatalf("%v: %s", err, data)
	}
	g.write(path, "announce: true\nchecks:\n  mine: grep -q good main.go\nstages:\n  - {name: fast, checks: [mine]}\n")
	trib(g.dir, true, "init", "-local")
	for _, dir := range []string{g.dir, other} {
		if files := g.git(dir, "status", "--porcelain"); files != "" {
			t.Errorf("init changed %s: %s", dir, files)
		}
	}
	trib(g.dir, false, "check", "mine")
	g.write(filepath.Join(other, "main.go"), "// good\n")
	g.git(other, "add", "main.go")
	g.write(filepath.Join(other, "main.go"), "// unstaged\n")
	trib(other, true, "check", "mine")
	before := g.git(g.dir, "ls-remote", "origin")
	if out := trib(other, true, "commit", "-m", "Good"); !strings.Contains(out, "skip") || !strings.Contains(out, "mine") {
		t.Fatal(out)
	}
	if msg := g.git(other, "log", "-1", "--format=%B"); strings.TrimSpace(msg) != "Good" {
		t.Errorf("private evidence in %q", msg)
	}
	if after := g.git(g.dir, "ls-remote", "origin"); after != before {
		t.Errorf("changed remote refs: %s", after)
	}
	trib(other, false, "run", "-local")

	g.write(filepath.Join(other, "trib.yaml"), "bad: settings\n")
	g.git(other, "add", "trib.yaml")
	trib(other, false, "check")
	g.write(filepath.Join(other, "trib.yaml"), string(data))
	g.git(other, "add", "trib.yaml")
	trib(other, false, "check", "mine")
	trib(other, true, "check", "test")
}
