package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
	"github.com/getstackit/trib/skills"
)

var hookManagers = []struct{ files, example string }{
	{".pre-commit-config.yaml", "- repo: local\n  hooks:\n    - id: trib\n      name: TRIB\n      language: system\n      entry: trib guard pre-commit\n      pass_filenames: false\n      always_run: true"},
	{".husky", "trib guard pre-commit || exit 1"},
	{"lefthook.yml lefthook.yaml .lefthook.yml .lefthook.yaml", "pre-commit:\n  jobs:\n    - run: trib guard pre-commit"},
	{"hk.pkl hk.toml", "Add a pre-commit step with check = \"trib guard pre-commit\""},
}

// hookAdvice never runs a project's tools or edits a managed hook.
func hookAdvice(ctx context.Context, repo git.Repository, out io.Writer) error {
	top, err := os.OpenRoot(repo.Dir)
	if err != nil {
		return err
	}
	defer top.Close()
	found := false
	for _, manager := range hookManagers {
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
		fmt.Fprintln(out, "Optional local checks with git commit: trib guard -commit-only on")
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
	repo := git.Repository{Dir: root}
	return errors.Join(diagnose(ctx, repo, *ref, os.Stdout), landingTimes(ctx, repo, *ref, os.Stdout))
}

// landingTimes says how long the first stage's checks take where they run before landing. A
// check that is quick on somebody's own machine can hold up a queue on a small one.
func landingTimes(ctx context.Context, repo git.Repository, ref string, out io.Writer) error {
	if _, err := repo.Run(ctx, "remote", "get-url", "origin"); err != nil {
		return nil
	}
	t, err := engine.Open(repo.Dir, out, engine.Options{Jobs: 1})
	if err != nil {
		return err
	}
	snapshot, err := t.Snapshot(ctx, ref)
	if err != nil || len(snapshot.Stages) == 0 {
		return err
	}
	fmt.Fprintln(out, slowest(snapshot.Stages[0]))
	return nil
}

func slowest(st engine.StageSnapshot) string {
	last := map[string]engine.CheckTime{}
	for _, timing := range st.Timings { // newest first
		if timing.By == "commit" {
			continue
		}
		for _, c := range timing.Checks {
			if _, newer := last[c.Name]; !newer && c.State == engine.CheckStatePassed {
				last[c.Name] = c
			}
		}
	}
	if len(last) == 0 {
		return "The watcher hasn't run these checks lately, so it isn't known how long they take there."
	}
	names := slices.SortedFunc(maps.Keys(last), func(a, b string) int { return cmp.Compare(last[b].Seconds, last[a].Seconds) })
	var said []string
	for _, name := range names[:min(3, len(names))] {
		one := name + " " + seconds(last[name].Seconds)
		if last[name].Memory > 0 {
			one += fmt.Sprintf(" with %v", last[name].Memory)
		}
		said = append(said, one)
	}
	return "Slowest where work lands: " + strings.Join(said, ", ")
}

// skillCopies says which copies of the skill in the repository differ from the one in here.
func skillCopies(top *os.Root) (old []string) {
	for _, name := range []string{".claude/skills/trib/SKILL.md", ".agents/skills/trib/SKILL.md", ".codex/skills/trib/SKILL.md"} {
		if data, err := top.ReadFile(name); err == nil && strings.TrimSpace(string(data)) != strings.TrimSpace(skills.Trib) {
			old = append(old, name)
		}
	}
	return old
}

var pinned = regexp.MustCompile(`(?m)^\s*"[^"\n]*/trib/apps/trib"\s*=\s*"([^"\n]+)"`)

// forgeAdvice says what the watcher heard from the forge about landing.
func forgeAdvice(w engine.Worker, out io.Writer) (problems []error) {
	switch f := w.Forge; {
	case f == nil:
		if !w.OnlyChecks {
			fmt.Fprintln(out, "The watcher didn't say whether the forge lets it land. That needs a forge under adapters in trib.yaml, and a watcher that asks.")
		}
	case f.Error != "":
		fmt.Fprintln(out, "The watcher couldn't find out whether the forge lets it land:", f.Error)
	case len(f.Obstacles) == 0:
		fmt.Fprintln(out, "The forge lets the watcher land work.")
	default:
		for _, o := range f.Obstacles {
			if o.Refuses {
				problems = append(problems, errors.New("nothing can land: "+obstacle(o)))
			} else {
				fmt.Fprintln(out, "Gets in the way:", obstacle(o))
			}
		}
	}
	return problems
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
	for _, line := range checkAdvice(cfg.Checks, func(name string) string { b, _ := top.ReadFile(name); return string(b) }) {
		fmt.Fprintln(out, line)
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
	if !w.Updated.IsZero() {
		problems = append(problems, forgeAdvice(w, out)...)
		if data, err := top.ReadFile("mise.toml"); err == nil {
			if pin := pinned.FindSubmatch(data); pin != nil && w.Version != "" && !strings.HasPrefix(w.Version, string(pin[1])) {
				fmt.Fprintf(out, "mise.toml installs trib %s, and the watcher runs %s. Use one that isn't newer than the watcher.\n", pin[1], w.Version)
			}
		}
	}
	for _, name := range skillCopies(top) {
		fmt.Fprintf(out, "%s differs from the skill of this trib. Renew it with trib skill > %s\n", name, name)
	}
	problems = append(problems, hookAdvice(ctx, repo, out))
	return errors.Join(problems...)
}
