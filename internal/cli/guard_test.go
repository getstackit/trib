package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/setup"
	"github.com/getstackit/trib/skills"
)

// The hooks run this binary as trib.
func TestMain(m *testing.M) {
	// A test posing as trib must never start the user's background listener.
	os.Setenv("TRIB_AGENT_LISTENER", "off")
	if os.Getenv("TRIB_TEST_AS_TRIB") == "1" {
		Main()
		return
	}
	os.Exit(m.Run())
}

type guarded struct {
	*testing.T
	dir string
	setup.Guard
	out bytes.Buffer
}

// newGuarded makes a clone whose main has a trib.yaml. Its trib believes that git has the
// given version.
func newGuarded(t *testing.T, version string) *guarded {
	t.Helper()
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("HOME", root)
	g := &guarded{T: t, dir: filepath.Join(root, "work")}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(root, "it's trib")
	g.write(program, "#!/bin/sh\nTRIB_TEST_AS_TRIB=1 exec '"+self+"' \"$@\"\n")
	if err := os.Chmod(program, 0o700); err != nil {
		t.Fatal(err)
	}
	g.Ref, g.Program, g.Out = "main", program, &g.out
	g.Repo = git.Repository{Dir: g.dir, Exec: func(c *exec.Cmd) error {
		if c.Args[1] == "version" && version != "" {
			_, err := c.Stdout.Write([]byte("git version " + version + "\n"))
			return err
		}
		return c.Run()
	}}
	g.git(root, "init", "-q", "--bare", "origin.git")
	g.git(root, "init", "-q", "-b", "main", "work")
	g.git(g.dir, "config", "--global", "user.name", "Ada")
	g.git(g.dir, "config", "--global", "user.email", "ada@example.com")
	g.git(g.dir, "remote", "add", "origin", "../origin.git")
	g.write(filepath.Join(g.dir, "trib.yaml"), "checks:\n  code: {run: \"true\", files: [\"*.go\"]}\n  all: \"true\"\nstages:\n  - {name: fast, checks: [code, all]}\n")
	g.write(filepath.Join(g.dir, "main.go"), "package main\n")
	g.git(g.dir, "add", ".")
	g.git(g.dir, "commit", "-qm", "Start")
	return g
}

func (g *guarded) write(name, text string) {
	g.Helper()
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		g.Fatal(err)
	}
}

func (g *guarded) try(dir string, args ...string) (string, error) {
	c := exec.Command("git", args...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	return string(out), err
}

func (g *guarded) git(dir string, args ...string) string {
	g.Helper()
	out, err := g.try(dir, args...)
	if err != nil {
		g.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}

func (g *guarded) turn(do func() error) string {
	g.Helper()
	g.out.Reset()
	if err := do(); err != nil {
		g.Fatal(err)
	}
	return g.out.String()
}

func (g *guarded) on() string {
	g.Helper()
	return g.turn(func() error { return g.On(g.Context()) })
}

func (g *guarded) off() string {
	g.Helper()
	return g.turn(func() error { return g.Off(g.Context()) })
}

// Hook files work with every git. Where git reads hooks from the configuration, that has to
// do the same.
func TestGuard(t *testing.T) {
	versions := map[string]string{"files": "2.53.1"}
	if exec.Command("git", "-c", "hook.x.event=pre-push", "-c", "hook.x.command=true", "hook", "list", "pre-push").Run() == nil {
		versions["config"] = "" // this git really does
	}
	for name, version := range versions {
		t.Run(name, func(t *testing.T) {
			g := newGuarded(t, version)
			if out := g.on(); strings.Count(out, "on   p") != 2 {
				t.Fatal(out)
			}
			g.git(g.dir, "push", "-q", "origin", "main") // trib needs one to land on
			g.git(g.dir, "switch", "-qc", "topic")

			g.write(filepath.Join(g.dir, "notes"), "a")
			g.git(g.dir, "add", ".")
			if out := g.git(g.dir, "commit", "-qm", "Notes"); !strings.Contains(out, "no pass yet for all\n") {
				t.Errorf("a commit without evidence says %q", out)
			}
			if out := g.git(g.dir, "commit", "-q", "--allow-empty", "-m", "Nothing new"); out != "" {
				t.Errorf("a commit that changes no files says %q", out)
			}

			// Evidence keeps it quiet, until an amend changes the files.
			trib := func(args ...string) string {
				t.Helper()
				c := exec.Command(g.Program, args...)
				c.Dir = g.dir
				out, err := c.CombinedOutput()
				if err != nil {
					t.Fatalf("trib %v: %v\n%s", args, err, out)
				}
				return string(out)
			}
			g.write(filepath.Join(g.dir, "main.go"), "package main // checked\n")
			g.git(g.dir, "add", ".")
			trib("commit", "-m", "Checked")
			if out := trib("guard", "post-commit"); out != "" {
				t.Errorf("a commit with evidence says %q", out)
			}
			g.write(filepath.Join(g.dir, "notes"), "b")
			if out := g.git(g.dir, "commit", "-qa", "--amend", "--no-edit"); !strings.Contains(out, "no pass yet for all\n") {
				t.Errorf("an amended commit says %q", out)
			}

			// The same goes for a linked worktree.
			tree := filepath.Join(filepath.Dir(g.dir), "tree")
			g.git(g.dir, "worktree", "add", "-q", "-b", "other", tree)
			for _, to := range []string{"origin", "../origin.git"} {
				out, err := g.try(tree, "push", to, "HEAD:main")
				if err == nil || !strings.Contains(out, "trib land") {
					t.Errorf("push to %s: %v\n%s", to, err, out)
				}
			}
			g.git(tree, "push", "-q", "origin", "other", "HEAD:refs/heads/x/main")
			g.git(filepath.Dir(g.dir), "init", "-q", "--bare", "fork.git")
			g.git(tree, "push", "-q", "../fork.git", "HEAD:main")
			g.git(tree, "push", "-q", "../fork.git", "+HEAD~1:main") // it has one now
			g.git(tree, "push", "-q", "--no-verify", "origin", "HEAD:main")

			// Without trib, nothing is in the way.
			if err := os.Rename(g.Program, g.Program+" away"); err != nil {
				t.Fatal(err)
			}
			if out := g.git(tree, "commit", "-q", "--allow-empty", "-m", "More"); out != "" {
				t.Errorf("without trib, a commit says %q", out)
			}
			g.git(tree, "push", "-q", "origin", "HEAD:main")
			if err := os.Rename(g.Program+" away", g.Program); err != nil {
				t.Fatal(err)
			}

			if out := g.off(); strings.Count(out, "off") != 2 {
				t.Error(out)
			}
			g.git(tree, "commit", "-q", "--allow-empty", "-m", "Even more")
			g.git(tree, "push", "-q", "origin", "HEAD:main")
		})
	}
}

func TestGuardLeavesOtherHooksAlone(t *testing.T) {
	g := newGuarded(t, "2.53.1")
	theirs := filepath.Join(g.dir, ".git/hooks/pre-push")
	g.write(theirs, "#!/bin/sh\necho theirs\n")
	refused := func(why string) string {
		t.Helper()
		err := g.On(t.Context())
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Fatalf("got %v, want %q", err, why)
		}
		if _, err := os.Stat(filepath.Join(g.dir, ".git/hooks/post-commit")); err == nil {
			t.Fatal("turned on one of the two")
		}
		return err.Error()
	}
	advice := refused("there is a pre-push hook already")
	if out := g.off(); strings.Count(out, "off") != 2 {
		t.Error(out)
	}
	// The line that it says to add works, and shows.
	_, line, _ := strings.Cut(advice, "pre-push:\n    ")
	line, _, _ = strings.Cut(line, "\n")
	g.write(theirs, "#!/bin/sh\n"+line+"\necho theirs\n")
	if err := os.Chmod(theirs, 0o700); err != nil {
		t.Fatal(err)
	}
	g.git(g.dir, "push", "-q", "--no-verify", "origin", "main")
	g.git(g.dir, "commit", "-q", "--allow-empty", "-m", "More")
	if out, err := g.try(g.dir, "push", "origin", "HEAD:main", "HEAD:refs/heads/x"); err == nil || strings.Contains(out, "theirs") {
		t.Errorf("their hook with the line: %v\n%s", err, out)
	}
	if out := g.turn(func() error { return g.State(t.Context()) }); !strings.HasPrefix(out, "on   pre-push") {
		t.Error(out)
	}
	g.off()
	if data, err := os.ReadFile(theirs); err != nil || !strings.Contains(string(data), "guard") {
		t.Errorf("changed a hook that isn't trib's: %s, %v", data, err)
	}

	g.git(g.dir, "config", "core.hooksPath", ".husky/_")
	refused("another tool keeps this clone's hooks in .husky/_")

	// A git that has both goes ahead.
	g.Repo.Exec = func(c *exec.Cmd) error {
		if c.Args[1] == "version" {
			_, err := c.Stdout.Write([]byte("git version 2.54.0\n"))
			return err
		}
		return c.Run()
	}
	g.on()
	if out := g.on(); strings.Count(out, "on   p") != 2 {
		t.Error(out)
	}
	if out := g.git(g.dir, "config", "--get-all", "hook.trib-pre-push.event"); out != "pre-push\n" {
		t.Errorf("events = %q", out)
	}
	g.off()
	if out, err := g.try(g.dir, "config", "--get-regexp", "^hook"); err == nil {
		t.Errorf("left %q", out)
	}
}

func TestGuardChecksGitIndex(t *testing.T) {
	g := newGuarded(t, "2.53.1")
	g.Checks = true
	if out := g.on(); !strings.Contains(out, "on   pre-commit") {
		t.Fatal(out)
	}
	g.write(filepath.Join(g.dir, "trib.yaml"), "checks:\n  code: grep -q good main.go\n  all: test ! -e bad\nstages:\n  - {name: fast, checks: [code, all]}\n")
	file := filepath.Join(g.dir, "main.go")
	g.write(file, "good")
	g.git(g.dir, "add", ".")
	g.write(file, "broken")
	if out := g.git(g.dir, "commit", "-qm", "staged"); out != "" {
		t.Fatal(out)
	}
	if out, err := g.try(g.dir, "commit", "-qa", "--amend", "--no-edit"); err == nil || !strings.Contains(out, "code") {
		t.Fatal(out, err)
	}
	g.write(file, "good again")
	g.write(filepath.Join(g.dir, "bad"), "")
	g.git(g.dir, "add", "bad")
	g.git(g.dir, "commit", "-qm", "partial", "--", "main.go")
	if out, err := g.try(g.dir, "commit", "-qm", "bad"); err == nil || !strings.Contains(out, "all") {
		t.Fatal(out, err)
	}
	g.Only = "code"
	g.on()
	g.git(g.dir, "commit", "-qm", "selected")
	tree := filepath.Join(filepath.Dir(g.dir), "linked")
	g.git(g.dir, "worktree", "add", "-q", "-b", "topic", tree)
	g.write(filepath.Join(tree, "main.go"), "broken")
	if _, err := g.try(tree, "commit", "-qam", "broken"); err == nil {
		t.Fatal("missed linked worktree")
	}
	g.off()
	g.git(tree, "commit", "-qam", "off")
}

func TestDoctorDistinguishesCLILandingFromPullRequests(t *testing.T) {
	g := newGuarded(t, "2.53.1")
	for _, tc := range []struct{ adapter, want string }{
		{"", "ignored until you set adapters.forge"},
		{"adapters:\n  forge: github\n", "github adapter also tracks pull requests"},
	} {
		g.write(filepath.Join(g.dir, "trib.yaml"), tc.adapter+"checks:\n  test:\n    run: echo ok\nstages:\n  - name: fast\n    checks: [test]\n")
		var out strings.Builder
		if err := diagnose(t.Context(), g.Repo, "main", &out); err != nil || !strings.Contains(out.String(), "trib land") || !strings.Contains(out.String(), tc.want) {
			t.Fatal(out.String(), err)
		}
	}
}

func TestDoctorFindsHookManager(t *testing.T) {
	g := newGuarded(t, "2.53.1")
	g.write(filepath.Join(g.dir, ".pre-commit-config.yaml"), "repos: []")
	var out strings.Builder
	if err := diagnose(t.Context(), g.Repo, "main", &out); err != nil || !strings.Contains(out.String(), "pass_filenames: false") || !strings.Contains(out.String(), "No cached watcher") {
		t.Fatal(out.String(), err)
	}
}

func TestGuardSharesPassesAcrossClones(t *testing.T) {
	g := newGuarded(t, "2.53.1")
	g.Share = true
	if out := g.on(); !strings.Contains(out, "on   commit-msg") {
		t.Fatal(out)
	}
	g.git(g.dir, "push", "-q", "origin", "main")
	g.git(g.dir, "switch", "-qc", "topic")
	g.write(filepath.Join(g.dir, "main.go"), "package main // share")
	g.git(g.dir, "add", ".")
	if _, err := g.try(g.dir, "commit", "-qm", ""); err == nil {
		t.Fatal("trailers turned a cancelled commit into a commit")
	}
	g.git(g.dir, "commit", "-qm", "plain\n\nSigned-off-by: Ada <ada@example.com>")
	g.git(g.dir, "commit", "-q", "--amend", "--no-edit")
	g.git(g.dir, "push", "-q", "origin", "topic")
	root := filepath.Dir(g.dir)
	g.git(root, "clone", "-q", "-b", "topic", "origin.git", "clone")
	clone := filepath.Join(root, "clone")
	body := g.git(clone, "log", "-1", "--format=%B")
	if strings.Count(body, "Trib-Evidence:") != 2 || !strings.Contains(body, "Signed-off-by: Ada") {
		t.Fatal(body)
	}
	cmd := exec.Command(g.Program, "guard", "post-commit")
	cmd.Dir = clone
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatal(err, string(out))
	}
	g.off()
}

func TestDoctorSaysWhatKeepsWorkFromLanding(t *testing.T) {
	ruleset := adapter.Obstacle{What: "a ruleset requires checks", URL: "https://example.com/rules", Refuses: true}
	merging := adapter.Obstacle{What: "auto-merge is allowed"}
	for name, c := range map[string]struct {
		forge       *engine.ForgeObstacles
		says, fails string
	}{
		"not asked": {nil, "didn't say", ""},
		"no answer": {&engine.ForgeObstacles{Error: "no token"}, "no token", ""},
		"nothing":   {&engine.ForgeObstacles{}, "lets the watcher land", ""},
		"both":      {&engine.ForgeObstacles{Obstacles: []adapter.Obstacle{ruleset, merging}}, "Gets in the way: auto-merge", "requires checks: https://example.com/rules"},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			err := errors.Join(forgeAdvice(engine.Worker{Forge: c.forge}, &out)...)
			if !strings.Contains(out.String(), c.says) || (err != nil) != (c.fails != "") || err != nil && !strings.Contains(err.Error(), c.fails) {
				t.Errorf("%s%v", out.String(), err)
			}
		})
	}
}

func TestDoctorFindsAnOldSkill(t *testing.T) {
	g := newGuarded(t, "2.53.1")
	for name, text := range map[string]string{".claude/skills/trib/SKILL.md": "old", ".agents/skills/trib/SKILL.md": skills.Trib} {
		if err := os.MkdirAll(filepath.Join(g.dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		g.write(filepath.Join(g.dir, name), text)
	}
	var out strings.Builder
	if err := diagnose(t.Context(), g.Repo, "main", &out); err != nil || !strings.Contains(out.String(), ".claude/skills/trib/SKILL.md differs") || strings.Contains(out.String(), ".agents") {
		t.Fatal(out.String(), err)
	}
}

func TestSlowestChecksWhereWorkLands(t *testing.T) {
	timing := func(by string, checks ...engine.CheckTime) engine.Timing {
		return engine.Timing{By: by, Checks: checks}
	}
	check := func(name string, seconds float64) engine.CheckTime {
		return engine.CheckTime{Name: name, State: engine.CheckStatePassed, Seconds: seconds}
	}
	st := engine.StageSnapshot{Timings: []engine.Timing{timing("commit", check("test", 1)), timing("land", check("lint", 60), check("test", 400)), timing("land", check("test", 900))}}
	if said := slowest(st); !strings.Contains(said, "test 6m40s, lint 1m0s") {
		t.Error(said)
	}
	if said := slowest(engine.StageSnapshot{Timings: []engine.Timing{timing("commit", check("test", 1))}}); !strings.Contains(said, "isn't known") {
		t.Error(said)
	}
}

func TestPrivateCommitHookLeavesPushesAlone(t *testing.T) {
	g := newGuarded(t, "2.53.1")
	g.git(g.dir, "rm", "trib.yaml")
	g.git(g.dir, "commit", "-qm", "No shared checks")
	dir := filepath.Join(g.dir, ".git", "trib")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	g.write(filepath.Join(dir, "trib.yaml"), "checks:\n  private: grep good main.go\nstages:\n  - {name: fast, checks: [private]}\n")
	push := filepath.Join(g.dir, ".git", "hooks", "pre-push")
	g.write(push, "mine")
	g.CommitOnly = true
	g.on()
	g.write(filepath.Join(g.dir, "main.go"), "bad")
	if out, err := g.try(g.dir, "commit", "-qam", "bad"); err == nil || !strings.Contains(out, "private") {
		t.Fatal(out, err)
	}
	g.write(filepath.Join(g.dir, "main.go"), "good")
	g.git(g.dir, "commit", "-qam", "good")
	g.off()
	if data, err := os.ReadFile(push); err != nil || string(data) != "mine" {
		t.Fatal(err, string(data))
	}
}
