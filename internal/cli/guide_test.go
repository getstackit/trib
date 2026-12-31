package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/setup"
)

func testGuide(t *testing.T) (*guarded, *guide) {
	t.Helper()
	g := newGuarded(t, "")
	g.git(g.dir, "rm", "trib.yaml")
	g.write(filepath.Join(g.dir, "Makefile"), "lint:\n\techo lint\ntest:\n\techo test\n")
	g.git(g.dir, "add", ".")
	g.git(g.dir, "commit", "-qm", "Project")
	m, err := inspectSetup(t.Context(), g.Repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	return g, m
}

func inputGuide(m *guide, keys ...rune) {
	for _, k := range keys {
		m.Update(tea.KeyPressMsg{Code: k})
	}
}

func TestOriginLabel(t *testing.T) {
	for remote, want := range map[string]string{
		"https://alice:secret@code.example.org:8443/org/project": "code.example.org",
		"git@code.example.org:org/project.git":                   "code.example.org",
		"/tmp/private.git":                                       "origin",
	} {
		if got := originLabel(remote); got != want {
			t.Errorf("originLabel(%q) = %q, want %q", remote, got, want)
		}
	}
}

func TestGuideScreens(t *testing.T) {
	g, m := testGuide(t)
	t.Setenv("NO_COLOR", "1")
	view := func() string {
		var rows []string
		for line := range strings.SplitSeq(ansi.Strip(m.View().Content), "\n") {
			if x := strings.TrimSpace(line); x != "" {
				rows = append(rows, x)
			}
		}
		return strings.Join(rows, "\n")
	}
	if got := view(); got != `TRIB  work
How would you like to use TRIB?
main  ·  origin
Found 2 checks. Test staged changes and reuse passing results.
› Try it myself
Keep checks in this clone and its worktrees.
Set up this project
Create a trib.yaml to review with the team.
↑↓ move   enter select   esc cancel` {
		t.Fatal(got)
	}
	inputGuide(m, tea.KeyEnter, tea.KeySpace)
	if got := view(); got != `TRIB  work
Choose checks   1 of 2
› [ ] lint  make lint
[x] test  make test
+ Add a check
From Makefile
space toggle   a all   e edit   v view   enter next   esc back` {
		t.Fatal(got)
	}
	inputGuide(m, 'v', tea.KeyEsc, tea.KeyEnter, tea.KeyEnter)
	if got := view(); !strings.Contains(got, "Checks     test") || !strings.Contains(got, "Settings   .git/trib/trib.yaml") {
		t.Fatal(got)
	}
	inputGuide(m, tea.KeyEsc, tea.KeyEsc)
	if m.enabled[0] || m.screen != "checks" {
		t.Fatal(view())
	}
	inputGuide(m, 'a', 'a', tea.KeyEnter)
	if m.problem == "" {
		t.Fatal(view())
	}
	inputGuide(m, 'q')
	if m.action != "" || g.git(g.dir, "status", "--porcelain") != "" {
		t.Fatal("setup changed files before confirmation")
	}
}

func TestGuideEditor(t *testing.T) {
	_, m := testGuide(t)
	inputGuide(m, tea.KeyEnter, 'e')
	m.name.SetValue("bad name")
	m.command.SetValue("printf check")
	inputGuide(m, tea.KeyTab, tea.KeyEnter)
	if m.problem == "" {
		t.Fatal("accepted invalid name")
	}
	m.name.SetValue("fmt")
	inputGuide(m, tea.KeyEnter)
	for _, name := range []string{"new", "another"} {
		m.cursor = len(m.checks)
		inputGuide(m, tea.KeyEnter)
		m.name.SetValue(name)
		m.command.SetValue("echo " + name)
		inputGuide(m, tea.KeyTab, tea.KeyEnter)
	}
	inputGuide(m, tea.KeyEnter, tea.KeyEnter)
	cfg, err := config.Parse(m.yaml)
	if err != nil || cfg.Checks["fmt"].Run != "printf check" || len(cfg.Checks) != 4 {
		t.Fatalf("%v %s", err, m.yaml)
	}
}

func TestGuidedSetupAndSharing(t *testing.T) {
	g, m := testGuide(t)
	t.Setenv("TRIB_TEST_AS_TRIB", "1")
	m.checks[0].Run = "grep -qx staged file"
	g.write(filepath.Join(g.dir, "file"), "staged")
	g.git(g.dir, "add", "file")
	g.write(filepath.Join(g.dir, "file"), "unstaged")
	before := g.git(g.dir, "write-tree")
	inputGuide(m, tea.KeyEnter, tea.KeyDown, tea.KeySpace, tea.KeyEnter, tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	if m.action != "run" {
		t.Fatal(m.action)
	}
	if err := m.apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := m.tryChecks(t.Context()); err != nil {
		t.Fatal(err)
	}
	original := string(m.yaml)
	m, err := inspectSetup(t.Context(), g.Repo, nil)
	if err != nil || !m.editable {
		t.Fatalf("%v, %s", err, original)
	}
	if info, err := os.Stat(filepath.Join(g.dir, ".git/trib/trib.yaml")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("private settings permissions", info, err)
	}
	// Leaving an edit must not change the private file copied for review.
	inputGuide(m, tea.KeyEnter, tea.KeySpace, tea.KeyEsc)
	inputGuide(m, tea.KeyDown, tea.KeyDown, tea.KeyEnter, tea.KeyDown, tea.KeyDown, tea.KeySpace, tea.KeyEnter, tea.KeyDown, tea.KeyEnter)
	if m.local || !m.installAgents || m.action != "run" {
		t.Fatalf("%v %v %s", m.local, m.installAgents, m.action)
	}
	if err := m.apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := m.tryChecks(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := g.git(g.dir, "write-tree"); got != before {
		t.Fatalf("changed index from %s to %s", before, got)
	}
	for _, name := range []string{".git/trib/trib.yaml", "trib.yaml"} {
		data, err := os.ReadFile(filepath.Join(g.dir, name))
		if err != nil || string(data) != original {
			t.Fatal(name, err, string(data))
		}
	}
	if missing, err := setup.MissingSkills(g.dir); err != nil || len(missing) != 0 {
		t.Fatal(missing, err)
	}
	if out := g.git(g.dir, "ls-remote", "origin"); out != "" {
		t.Fatal(out)
	}
}

func TestGuidePreservesHooksAndSettings(t *testing.T) {
	g, m := testGuide(t)
	g.write(filepath.Join(g.dir, ".pre-commit-config.yaml"), "mine")
	data := []byte("# custom settings\nchecks:\n  test: exit 1\nstages:\n  - {name: fast, checks: [test]}\ncleanup: never\n")
	if err := m.private.Save(data); err != nil {
		t.Fatal(err)
	}
	m, err := inspectSetup(t.Context(), g.Repo, nil)
	if err != nil || m.editable || m.hook == "" {
		t.Fatal(err)
	}
	m.choose("share")
	for _, row := range m.choices() {
		if row.id == "hook" {
			t.Fatal("offered to replace existing hook")
		}
	}
	m.review()
	if string(m.yaml) != string(data) {
		t.Fatal("lost custom settings")
	}
	g.write(filepath.Join(g.dir, "trib.yaml"), "changed")
	if err := m.apply(t.Context()); err == nil {
		t.Fatal("overwrote concurrent edits")
	}
}

func TestGuideNarrowTerminal(t *testing.T) {
	_, m := testGuide(t)
	m.branch = "branch\x1b[2J"
	for _, screen := range []string{"start", "checks", "workflow", "review", "edit"} {
		if screen == "edit" {
			m.edit(0)
		} else {
			m.screen = screen
		}
		m.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
		v := m.View().Content
		if strings.Contains(v, "\x1b[2J") || strings.Count(v, "\n") >= 13 {
			t.Fatalf("%s: %q", screen, v)
		}
		for line := range strings.SplitSeq(v, "\n") {
			if ansi.StringWidth(line) > 36 {
				t.Errorf("%s width %d: %q", screen, ansi.StringWidth(line), line)
			}
		}
	}
}
