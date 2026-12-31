package setup

import (
	"context"
	"os"
	"strings"

	"github.com/getstackit/trib/internal/git"
)

var hookManagers = []struct{ files, example string }{
	{".pre-commit-config.yaml", "- repo: local\n  hooks:\n    - id: trib\n      name: TRIB\n      language: system\n      entry: trib guard pre-commit\n      pass_filenames: false\n      always_run: true"},
	{".husky", "trib guard pre-commit || exit 1"},
	{"lefthook.yml lefthook.yaml .lefthook.yml .lefthook.yaml", "pre-commit:\n  jobs:\n    - run: trib guard pre-commit"},
	{"hk.pkl hk.toml", "Add a pre-commit step with check = \"trib guard pre-commit\""},
}

type HookManager struct{ File, Example string }

type PreCommit struct {
	Managers                   []HookManager
	Directory, File            string
	Configured, Managed, Other bool
}

func hooksPath(ctx context.Context, repo git.Repository) string {
	path, _ := repo.Run(ctx, "config", "--get", "core.hooksPath")
	return path
}

// InspectPreCommit never executes a project's hooks or tools.
func InspectPreCommit(ctx context.Context, repo git.Repository, top *os.Root) PreCommit {
	h := PreCommit{Directory: hooksPath(ctx, repo)}
	command, _ := repo.Run(ctx, "config", "--get", guardSection("pre-commit")+".command")
	h.Configured = command != ""
	events, _ := repo.Run(ctx, "config", "--get-regexp", "^hook\\..*\\.event$", "^pre-commit$")
	h.Other = events != "" && !h.Configured
	for _, m := range hookManagers {
		for file := range strings.FieldsSeq(m.files) {
			if _, err := top.Lstat(file); err == nil {
				h.Managers = append(h.Managers, HookManager{file, m.example})
				break
			}
		}
	}
	if path, err := repo.Run(ctx, "rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-commit"); err == nil {
		if info, err := os.Lstat(path); err == nil {
			h.File = path
			if info.Mode().IsRegular() {
				data, _ := os.ReadFile(path)
				h.Managed = strings.Contains(string(data), guardMark)
			}
		}
	}
	return h
}

func (h PreCommit) Existing() string {
	switch {
	case h.Configured || h.Managed:
		return "TRIB"
	case h.Directory != "":
		return h.Directory
	case h.File != "":
		return "pre-commit"
	case len(h.Managers) > 0:
		return h.Managers[0].File
	case h.Other:
		return "Git configuration"
	}
	return ""
}
