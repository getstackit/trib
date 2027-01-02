package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
)

var startCmd = command{
	name: "start", run: branchCommand, shared: refHelp,
	help: `  trib start "what it is"                show that work on the current branch has begun,
                                         before there is anything to push
      -scope name                        group this work with a task
`,
}

var dropCmd = command{
	name: "drop", run: branchCommand, shared: refHelp,
	help: `  trib drop                              stop showing it, if it won't land; its commits
                                         stay, and pushing another brings it back
`,
}

var hotfixCmd = command{
	name: "hotfix", run: branchCommand,
	help: `  trib hotfix [-ref main] stage [branch]
                                         make a branch for a hotfix, off what the stage's
                                         environment runs; without a branch, show the
                                         hotfixes there and whether main has them
`,
}

func checkNames(flags *flag.FlagSet) error {
	var err error
	flags.Visit(func(f *flag.Flag) {
		if (f.Name == "scope" || f.Name == "after") && f.Value.String() == "" {
			err = fmt.Errorf("-%s needs a name", f.Name)
		}
	})
	return err
}

func branchCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var title, scope string
	if flags.Name() == "start" {
		flags.StringVar(&scope, "scope", os.Getenv("TRIB_SCOPE"), "")
	}
	repo := targetFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := checkNames(flags); err != nil {
		return err
	}
	switch flags.Name() {
	case "start":
		if flags.NArg() != 1 {
			return errors.New("start needs a title in quotes, such as trib start \"Show pull requests\"")
		}
		title = flags.Arg(0)
	case "hotfix":
		if flags.NArg() < 1 || flags.NArg() > 2 {
			return errors.New("hotfix needs the name of a stage, and then maybe one for a new branch, such as trib hotfix production fix/login; flags go first")
		}
	case "drop":
		if flags.NArg() > 0 {
			return fmt.Errorf("unexpected argument %q", flags.Arg(0))
		}
	}
	t, err := repo.open()
	if err != nil {
		return err
	}
	switch flags.Name() {
	case "start":
		return t.StartScoped(ctx, repo.ref, title, scope)
	case "drop":
		return t.Drop(ctx, repo.ref)
	default:
		return hotfix(ctx, os.Stdout, t, repo.ref, flags.Arg(0), flags.Arg(1))
	}
}
