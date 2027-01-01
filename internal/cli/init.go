package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/getstackit/trib/adapters/ci"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/setup"
	"golang.org/x/term"
)

var initCmd = command{
	name: "init", run: initCommand,
	help: `  trib init                              choose checks and where to keep them in a
                                         terminal, or draft project files in a script
      -interactive                       ask even with flags or redirected input
      -plain                             use line prompts without terminal controls
      -interactive=false                 draft project files without prompting
      -dry-run                           preview files without writing them
      -local                             draft checks for trib check and trib commit
                                         in this clone, shared by its worktrees
      -shared                            for a project that joins a running trib: its
                                         workers have none of the project's tools, no
                                         database and little memory
      -split-mise task                   separate the dependencies of an aggregate
      -mise task[,task...]               choose mise tasks instead of detecting checks.
                                         Repeat for separate checks. Tasks in one flag
                                         run in order in the same checkout.
`,
}

func initCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	terminal := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
	interactive := flags.Bool("interactive", terminal && len(args) == 0, "")
	plain := flags.Bool("plain", false, "")
	dry := flags.Bool("dry-run", false, "")
	local := flags.Bool("local", false, "")
	shared := flags.Bool("shared", false, "")
	split := flags.String("split-mise", "", "")
	var groups []string
	flags.Func("mise", "", func(value string) error {
		groups = append(groups, value)
		return nil
	})
	if err := parse(flags, args); err != nil {
		return err
	}
	if *local && *shared {
		return fmt.Errorf("choose -local or -shared")
	}
	root, err := git.Repository{Dir: "."}.TopLevel(ctx)
	if err != nil {
		return fmt.Errorf("trib init has to run in a git repository with a working copy: %w", err)
	}
	sources := ci.Sources
	if len(groups) > 0 {
		sources = []setup.Source{setup.Mise(groups)}
	}
	if *split != "" {
		if len(groups) > 0 {
			return fmt.Errorf("choose -mise or -split-mise")
		}
		sources = []setup.Source{setup.SplitMise(*split)}
	}
	repo := git.Repository{Dir: root}
	opts := setup.Options{DryRun: *dry}
	if (*interactive || *plain) && !*dry {
		if !*plain && terminal && os.Getenv("TERM") != "dumb" && !*local && !*shared {
			return runGuide(ctx, repo, sources)
		}
		p := initPrompts{ctx, bufio.NewReader(os.Stdin), os.Stdout}
		if !*local && !*shared {
			*local, *shared, err = p.destination(root)
			if err != nil {
				return finishInit(err)
			}
		}
		opts.Choose, opts.Confirm = p.checks, p.confirm
	}
	if *local {
		common, err := repo.Run(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return err
		}
		return finishInit(opts.DraftLocal(root, common, os.Stdout, sources...))
	}
	if *shared {
		sources = append([]setup.Source{setup.Shared}, sources...)
	}
	if err := opts.DraftProject(root, os.Stdout, sources...); err != nil {
		return finishInit(err)
	}
	return hookAdvice(ctx, repo, os.Stdout)
}

func finishInit(err error) error {
	if errors.Is(err, errInitCanceled) {
		fmt.Println("No files changed.")
		return nil
	}
	return err
}
