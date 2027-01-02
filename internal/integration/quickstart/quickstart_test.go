// Package quickstart has no code. Its test does what the quickstart tells people to do.
package quickstart

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/cli"
	"github.com/getstackit/trib/skills"
)

// TestMain is trib itself when the test runs its own program under that name.
func TestMain(m *testing.M) {
	// A test posing as trib must never start the user's background listener.
	os.Setenv("TRIB_AGENT_LISTENER", "off")
	if filepath.Base(os.Args[0]) == "trib" {
		cli.Main()
		return
	}
	os.Exit(m.Run())
}

var blocks = regexp.MustCompile("(?s)```sh\n(.*?)```")

func TestQuickstartWorks(t *testing.T) {
	page, err := os.ReadFile("../../../doc/src/quickstart.md")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	bin, home, work := filepath.Join(root, "bin"), filepath.Join(root, "home"), filepath.Join(root, "work")
	agents := []string{filepath.Join(home, ".claude"), filepath.Join(home, ".codex")}
	for _, dir := range append([]string{bin, home, work}, agents...) {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "trib"), program, 0o755); err != nil {
		t.Fatal(err)
	}
	// Nothing of whoever runs this, such as their name, may make it work.
	env := []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + root,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_AUTHOR_NAME=Ann", "GIT_AUTHOR_EMAIL=ann@example.com",
		"GIT_COMMITTER_NAME=Ann", "GIT_COMMITTER_EMAIL=ann@example.com",
	}
	bash := func(commands string) (string, error) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", "-ec", commands)
		cmd.Dir, cmd.Env, cmd.WaitDelay = work, env, time.Second
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	failed := 0
	for _, m := range blocks.FindAllStringSubmatch(string(page), -1) {
		commands := m[1]
		if strings.HasPrefix(commands, "brew ") {
			continue // release-downloads looks at the formula
		}
		out, err := bash(commands)
		var exit *exec.ExitError
		if strings.Contains(commands, "goodbye > ") { // the page says that this one fails
			failed++
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Fatalf("this should end with status 1, and ended with %v:\n%s\n%s", err, commands, out)
			}
			if out, err := bash("git diff --cached --name-only"); err != nil || out != "greeting.txt\n" {
				t.Errorf("the change should stay staged, and what is staged is %q, %v", out, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("this fails with %v:\n%s\n%s", err, commands, out)
		}
		if strings.HasPrefix(commands, "git init") {
			work = filepath.Join(work, "trib-demo")
		}
		for command, says := range map[string]string{"git log": "Trib-Evidence: greeting ", "trib run": "skip  greeting"} {
			if strings.Contains(commands, command) && !strings.Contains(out, says) {
				t.Errorf("%s should say %q:\n%s", command, says, out)
			}
		}
	}
	for _, dir := range agents {
		path := filepath.Join(dir, "skills", "trib", "SKILL.md")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
		} else if string(data) != skills.Trib {
			t.Errorf("quickstart installed a different skill at %s", path)
		}
	}
	if failed != 1 {
		t.Errorf("found %d blocks that should fail, not 1. Has the page changed?", failed)
	}
	if out, err := bash("git diff --exit-code confidence/fast HEAD && git rev-list --count HEAD"); err != nil || out != "3\n" {
		t.Errorf("confidence/fast should be at the third commit: %v\n%s", err, out)
	}
}
