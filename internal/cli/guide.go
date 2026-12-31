package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/setup"
	"github.com/getstackit/trib/skills"
)

type setupInfo struct {
	repo                 git.Repository
	project, private     setup.Settings
	branch, origin, hook string
	agents               []string
	pending              []string
	head                 bool
	original             []setup.Check
}

func inspectSetup(ctx context.Context, repo git.Repository, sources []setup.Source) (*guide, error) {
	common, err := repo.Run(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	m := &guide{width: 80, height: 24, screen: "start"}
	m.repo = repo
	m.project, err = setup.ReadSettings(repo.Dir, false)
	if err != nil {
		return nil, err
	}
	m.private, err = setup.ReadSettings(common, true)
	if err != nil {
		return nil, err
	}
	m.local = m.project.Data == nil
	m.branch, _ = repo.CurrentBranch(ctx)
	if m.branch == "" {
		m.branch = "detached HEAD"
	}
	_, err = repo.Run(ctx, "rev-parse", "--verify", "HEAD")
	m.head = err == nil
	if remote, err := repo.Run(ctx, "remote", "get-url", "origin"); err == nil {
		m.origin = originLabel(remote)
	}
	top, err := os.OpenRoot(repo.Dir)
	if err != nil {
		return nil, err
	}
	defer top.Close()
	for _, dir := range []string{".claude", ".agents", ".codex", "AGENTS.md", "CLAUDE.md"} {
		if _, err := top.Lstat(dir); err == nil {
			m.agents = append(m.agents, dir)
		}
	}
	m.pending, err = setup.MissingSkills(repo.Dir)
	if err != nil {
		return nil, err
	}
	m.hook = existingHook(ctx, repo, top)
	var draft setup.Draft
	if m.settings().Data != nil {
		draft, m.editable, err = setup.ReadDraft(m.settings().Data)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", m.settings().Name, err)
		}
	} else {
		m.editable = true
		if err := draft.Detect(top.FS(), sources); err != nil {
			return nil, err
		}
	}
	m.original = draft.Checks
	m.resetChecks()
	return m, nil
}

// Display just the host. Remote URLs can contain credentials.
func originLabel(remote string) string {
	if u, err := url.Parse(remote); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	// Git also accepts user@host:path.
	if left, _, ok := strings.Cut(remote, ":"); ok && !strings.Contains(left, "/") {
		if _, host, ok := strings.Cut(left, "@"); ok && host != "" {
			return host
		}
	}
	return "origin"
}

func existingHook(ctx context.Context, repo git.Repository, top *os.Root) string {
	if cmd, _ := repo.Run(ctx, "config", "--get", "hook.trib-pre-commit.command"); cmd != "" {
		return "TRIB"
	}
	if hp, _ := repo.Run(ctx, "config", "--get", "core.hooksPath"); hp != "" {
		return hp
	}
	if path, err := repo.Run(ctx, "rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-commit"); err == nil {
		if _, err := os.Lstat(path); err == nil {
			return "pre-commit"
		}
	}
	for _, mgr := range hookManagers {
		for name := range strings.FieldsSeq(mgr.files) {
			if _, err := top.Lstat(name); err == nil {
				return name
			}
		}
	}
	if line, _ := repo.Run(ctx, "config", "--get-regexp", "^hook\\..*\\.event$", "^pre-commit$"); line != "" {
		return "Git configuration"
	}
	return ""
}

func runGuide(ctx context.Context, repo git.Repository, sources []setup.Source) error {
	m, err := inspectSetup(ctx, repo, sources)
	if err != nil {
		return err
	}
	for {
		if _, err = tea.NewProgram(m, tea.WithContext(ctx)).Run(); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if m.action == "" {
			fmt.Println("No files changed.")
			return nil
		}
		if m.action == "remove" {
			if err := m.private.Save(nil); err != nil {
				return err
			}
			fmt.Println("Removed private checks. Git hooks and project files are unchanged.")
			return nil
		}
		if m.action == "health" {
			return m.health(ctx)
		}
		if err = m.apply(ctx); err != nil {
			return err
		}
		if m.action != "run" {
			return nil
		}
		edit, err := m.firstRun(ctx)
		if err != nil || !edit {
			return err
		}
		m, err = inspectSetup(ctx, repo, sources)
		if err != nil {
			return err
		}
		if m.editable {
			m.next("checks")
		}
	}
}

func (m *guide) health(ctx context.Context) error {
	if !m.local {
		return diagnose(ctx, m.repo, "main", os.Stdout)
	}
	fmt.Println("Private checks in", filepath.Join(m.private.Root, m.private.Name))
	for _, c := range m.checks {
		fmt.Printf("  %s  %s\n", cleanSetup(c.Name), cleanSetup(setup.FirstLine(c.Run)))
		if issue := checkWarning(c); issue != "" {
			fmt.Println("   ", issue)
		}
	}
	fmt.Println("Use trib check to test staged files.")
	return hookAdvice(ctx, m.repo, os.Stdout)
}

func (m *guide) apply(ctx context.Context) error {
	file := m.settings()
	if err := file.Save(m.yaml); err != nil {
		return err
	}
	fmt.Println("TRIB configuration ·", filepath.Join(file.Root, file.Name))
	if m.installAgents && !m.local {
		if err := setup.AddSkills(m.repo.Dir, m.pending); err != nil {
			return err
		}
		for _, name := range m.pending {
			fmt.Println("Added", name)
		}
	}
	if m.prepareWatcher && !m.local {
		_, lock, err := managedWatcher(ctx, m.repo.Dir)
		if err != nil {
			return fmt.Errorf("saved checks but couldn't prepare watcher: %w", err)
		}
		lock.Close()
		fmt.Println("Watcher repository ready.")
	}
	if m.installHook {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		g := setup.Guard{Repo: m.repo, Program: exe, Ref: "main", Out: io.Discard, CommitOnly: true}
		if err := g.On(ctx); err != nil {
			return fmt.Errorf("saved checks but couldn't enable the pre-commit hook: %w", err)
		}
		fmt.Println("Git will check staged changes on commit. Undo with trib guard -commit-only off.")
	}
	if m.hook != "" && m.hook != "TRIB" {
		if err := hookAdvice(ctx, m.repo, os.Stdout); err != nil {
			return err
		}
	}
	if !m.local {
		fmt.Println("Review and stage the project files before using trib check or trib commit.")
		if m.origin != "" {
			fmt.Println("Once configured on main, trib watch -managed can verify origin/main and publish results. No watcher has been started.")
		}
	} else {
		fmt.Println("Private checks are ready in all worktrees. Run trib check or trib commit -m \"your message\".")
	}
	return nil
}

func (m *guide) firstRun(ctx context.Context) (bool, error) {
	p := initPrompts{ctx, bufio.NewReader(os.Stdin), os.Stdout}
	for {
		start := time.Now()
		err := m.tryChecks(ctx)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if err == nil {
			fmt.Printf("\nChecks finished in %s. TRIB can reuse passes when their inputs stay the same.\n", time.Since(start).Round(time.Millisecond))
			return false, nil
		}
		if !errors.Is(err, engine.ErrChecksFailed) {
			fmt.Printf("\n%v\n", err)
		}
		fmt.Println("Setup saved. Checks use staged files in separate checkouts. Check the command, tools and dependencies.")
		prompt := "Retry or finish? [r/F] "
		if m.editable {
			prompt = "Retry, edit checks or finish? [r/e/F] "
		}
		answer, askErr := p.ask(prompt)
		if askErr != nil && !errors.Is(askErr, errInitCanceled) {
			return false, askErr
		}
		switch strings.ToLower(answer) {
		case "r", "retry":
			continue
		case "e", "edit":
			if m.editable {
				return true, nil
			}
			return false, err
		default:
			return false, err
		}
	}
}

// Check the proposed project files in a temporary index. The user's staged
// changes must stay exactly as they were, even when a check fails.
func (m *guide) tryChecks(ctx context.Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "check")
	cmd.Dir, cmd.Stdout, cmd.Stderr = m.repo.Dir, os.Stdout, os.Stderr
	if !m.local {
		dir, err := os.MkdirTemp("", "trib-init-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
		tree, err := m.repo.WriteTree(ctx)
		if err != nil {
			return err
		}
		if _, err := m.repo.RunEnv(ctx, env, "", "read-tree", tree); err != nil {
			return err
		}
		files := map[string]string{config.File: string(m.yaml)}
		if m.installAgents {
			for _, name := range m.pending {
				files[name] = skills.Trib
			}
		}
		for name, data := range files {
			sha, err := m.repo.Input(ctx, data, "hash-object", "-w", "--stdin")
			if err != nil {
				return err
			}
			if _, err := m.repo.RunEnv(ctx, env, "", "update-index", "--add", "--cacheinfo", "100644", sha, name); err != nil {
				return err
			}
		}
		cmd.Env = append(os.Environ(), env...)
	} else if names, err := m.repo.Run(ctx, "ls-files", "--", config.File); err != nil || names != "" {
		return errors.New("review the staged trib.yaml before running private checks")
	}
	if err := cmd.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
			return engine.ErrChecksFailed
		}
		return fmt.Errorf("initial check did not pass: %w", err)
	}
	return nil
}

func checkWarning(c setup.Check) string {
	if c.Postgres != nil {
		return "Needs a running PostgreSQL service"
	}
	parts := strings.Fields(strings.TrimPrefix(c.Run, "set -e\n"))
	if len(parts) == 0 {
		return ""
	}
	tool := parts[0]
	if len(c.Mise) > 0 {
		tool = "mise"
	}
	if slices.Contains([]string{"cd", "export", "if", "test", "set", "for", "echo", "true", "false", "."}, tool) || strings.ContainsAny(tool, "/=$'\\\";") {
		return ""
	}
	if _, err := exec.LookPath(tool); err != nil {
		return "Missing from PATH: " + cleanSetup(tool)
	}
	return ""
}
