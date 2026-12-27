package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// hookAdvice never runs a project's tools or edits a managed hook.
func hookAdvice(ctx context.Context, repo git.Repository, out io.Writer) error {
	top, err := os.OpenRoot(repo.Dir)
	if err != nil {
		return err
	}
	defer top.Close()
	found := false
	for _, manager := range []struct{ files, example string }{
		{".pre-commit-config.yaml", "- repo: local\n  hooks:\n    - id: trib\n      name: TRIB\n      language: system\n      entry: trib guard pre-commit\n      pass_filenames: false\n      always_run: true"},
		{".husky", "trib guard pre-commit || exit 1"},
		{"lefthook.yml lefthook.yaml .lefthook.yml .lefthook.yaml", "pre-commit:\n  jobs:\n    - run: trib guard pre-commit"},
		{"hk.pkl hk.toml", "Add a pre-commit step with check = \"trib guard pre-commit\""},
	} {
		for name := range strings.FieldsSeq(manager.files) {
			if _, err := top.Stat(name); err == nil {
				fmt.Fprintf(out, "\nFound %s. Replace equivalent checks in pre-commit with\n%s\n", name, manager.example)
				found = true
				break
			}
		}
	}
	if path, err := repo.Run(ctx, "rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-commit"); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			found = true
			if strings.Contains(string(data), "guard ") {
				fmt.Fprintln(out, "TRIB is in", path)
			} else {
				fmt.Fprintln(out, "Existing hook at", path)
				fmt.Fprintln(out, "Run trib guard pre-commit after staging fixes. Replace any duplicate checks.")
			}
		}
	}
	if line, err := repo.Run(ctx, "config", "--get", "hook.trib-pre-commit.command"); err == nil && line != "" {
		found = true
		fmt.Fprintln(out, "TRIB pre-commit hook enabled in Git configuration")
	}
	if !found {
		fmt.Fprintln(out, "Optional local checks with git commit: trib guard -checks on")
	}
	return nil
}

func doctorCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	ref := flags.String("ref", "main", "")
	if err := parse(flags, args); err != nil {
		return err
	}
	root, err := (git.Repository{Dir: "."}).TopLevel(ctx)
	if err != nil {
		return err
	}
	return diagnose(ctx, git.Repository{Dir: root}, *ref, os.Stdout)
}

func diagnose(ctx context.Context, repo git.Repository, ref string, out io.Writer) error {
	top, err := os.OpenRoot(repo.Dir)
	if err != nil {
		return err
	}
	defer top.Close()
	data, err := top.ReadFile(config.File)
	if err != nil {
		return fmt.Errorf("%w, try trib init -dry-run", err)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "First stage", cfg.Stages[0].Name, "checks", strings.Join(cfg.Stages[0].Checks, ", "))
	var problems []error
	for _, c := range cfg.Checks {
		if len(c.Mise) > 0 {
			if _, err := exec.LookPath("mise"); err != nil {
				problems = append(problems, errors.New("install mise to run local checks"))
			}
			if warning := config.LooseTools(func(name string) string { b, _ := top.ReadFile(name); return string(b) }, cfg.MiseFolders()); warning != "" {
				fmt.Fprintln(out, warning)
			}
			break
		}
	}
	if _, err := repo.Run(ctx, "remote", "get-url", "origin"); err != nil {
		fmt.Fprintln(out, "No origin remote. Local checks work, landing needs origin.")
	}
	var w engine.Worker
	report, err := repo.Run(ctx, "show", protocol.Workers+ref+":report.json")
	switch {
	case err != nil || json.Unmarshal([]byte(report), &w) != nil:
		fmt.Fprintln(out, "No cached watcher report. Run trib status to refresh it.")
	case w.OnlyChecks:
		fmt.Fprintln(out, "The watcher checks commits but does not land work.")
	case !slices.Contains(w.Capabilities, "request-evidence"):
		fmt.Fprintln(out, "The last watcher report lacks request-evidence. Upgrade the watcher for local reuse.")
	default:
		fmt.Fprintln(out, "The last watcher report supports evidence from git commit.")
	}
	problems = append(problems, hookAdvice(ctx, repo, out))
	return errors.Join(problems...)
}
