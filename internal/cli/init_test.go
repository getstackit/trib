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

func TestInteractiveInit(t *testing.T) {
	g := newGuarded(t, "")
	start := func(t *testing.T, project string) (string, func(string, ...string) string) {
		t.Helper()
		dir := t.TempDir()
		g.git(dir, "init", "-q", "-b", "main")
		if project != "" {
			g.write(filepath.Join(dir, "Makefile"), project)
		}
		return dir, func(input string, args ...string) string {
			t.Helper()
			cmd := exec.Command(g.Program, append([]string{"init"}, args...)...)
			cmd.Dir = dir
			cmd.Stdin = strings.NewReader(input)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("init %v: %v\n%s", args, err, out)
			}
			return string(out)
		}
	}
	read := func(dir, name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	const makefile = "lint:\n\techo lint\ntest:\n\techo test\n"
	const private = ".git/trib/trib.yaml"
	t.Run("private by default", func(t *testing.T) {
		dir, init := start(t, makefile)
		out := init("wrong\n\n1,1\n0\n2\nmaybe\ny\n", "-interactive")
		data := read(dir, private)
		if !strings.Contains(out, data) || !strings.Contains(data, "make test") || strings.Contains(data, "make lint") {
			t.Fatal(out, data)
		}
		if files := g.git(dir, "status", "--porcelain"); strings.TrimSpace(files) != "?? Makefile" {
			t.Fatal(files)
		}
		if out := init("\n", "-interactive"); strings.Contains(out, "Detected checks") || read(dir, private) != data {
			t.Fatal(out)
		}
	})
	t.Run("custom command", func(t *testing.T) {
		dir, init := start(t, "")
		out := init("2\n\nxcodebuild test -scheme Example\n\n", "-interactive")
		data := read(dir, "trib.yaml")
		if !strings.Contains(out, data) || !strings.Contains(data, "xcodebuild test -scheme Example") {
			t.Fatal(out)
		}
		for _, name := range []string{".agents/skills/trib/SKILL.md", ".claude/skills/trib/SKILL.md"} {
			if !strings.Contains(out, name) || read(dir, name) == "" {
				t.Fatal(out)
			}
		}
	})
	t.Run("project already configured", func(t *testing.T) {
		dir, init := start(t, makefile)
		g.write(filepath.Join(dir, "trib.yaml"), "mine")
		out := init("n\n", "-interactive")
		if strings.Contains(out, "Choose a setup") || !strings.Contains(out, "No files changed") || read(dir, "trib.yaml") != "mine" {
			t.Fatal(out)
		}
	})
	t.Run("cancel before any writes", func(t *testing.T) {
		dir, init := start(t, makefile)
		for _, input := range []string{"q\n", "\nq\n", "\nc\necho custom\nn\n", "2\n1,2\n", "3\n\nn\n"} {
			out := init(input, "-interactive")
			if !strings.Contains(out, "No files changed") || strings.HasPrefix(input, "3") && !strings.Contains(out, "scripts/tools.sh") {
				t.Fatal(out)
			}
			if files := g.git(dir, "status", "--porcelain"); strings.TrimSpace(files) != "?? Makefile" {
				t.Fatal(files)
			}
			if _, err := os.Stat(filepath.Join(dir, private)); !os.IsNotExist(err) {
				t.Fatalf("private file after cancellation: %v", err)
			}
		}
	})
	t.Run("scripts", func(t *testing.T) {
		dir, init := start(t, makefile)
		for _, args := range [][]string{{"-dry-run"}, {"-interactive", "-dry-run"}, {}} {
			if out := init("q\n", args...); strings.Contains(out, "Choose a setup") || !strings.Contains(out, "make lint") {
				t.Fatal(out)
			}
		}
		if !strings.Contains(read(dir, "trib.yaml"), "make test") {
			t.Fatal("missing detected check")
		}
	})
}
