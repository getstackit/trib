package cli

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getstackit/trib/skills"
)

func TestAgentInstall(t *testing.T) {
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	claude := filepath.Join(home, ".claude/skills/trib/SKILL.md")
	codex := filepath.Join(home, ".codex/skills/trib/SKILL.md")
	install := func(args ...string) error {
		return run(t.Context(), append([]string{"agent", "install"}, args...), io.Discard)
	}
	for _, args := range [][]string{nil, {"--format=claude,unknown"}, {"--format="}, {"--format", "codex", "extra"}} {
		if err := install(args...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if files, err := os.ReadDir(home); err != nil || len(files) != 0 {
		t.Fatalf("home after failed installs: %v, %v", files, err)
	}

	if err := os.Mkdir(filepath.Join(home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := install(); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(codex); err != nil || string(data) != skills.Trib {
			t.Fatalf("expected the bundled skill at %s, got %v", codex, err)
		}
	}
	if err := os.WriteFile(codex, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := install("--format", "claude,codex"); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("expected overwrite warning, got %v", err)
	}
	if _, err := os.Stat(claude); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected Claude skill: %v", err)
	}
	if data, err := os.ReadFile(codex); err != nil || string(data) != "mine" {
		t.Fatalf("changed existing skill: %q, %v", data, err)
	}
	if err := install("--format=claude-code", "--format", "claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(claude); err != nil {
		t.Fatal(err)
	}
	if err := install("--format=codex,claude", "--force"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{claude, codex} {
		if data, err := os.ReadFile(path); err != nil || string(data) != skills.Trib {
			t.Fatalf("expected the bundled skill at %s, got %v", path, err)
		}
	}
}
