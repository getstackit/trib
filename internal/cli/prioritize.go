package cli

import (
	"context"
	"flag"
	"fmt"

	"github.com/getstackit/trib/internal/engine"
)

var prioritizeCmd = command{
	name: "prioritize", run: prioritizeCommand,
	help: `  trib prioritize [-ref main] [branch]   put a change before all others in the queue, only
                                         if a person asked for that; without a branch,
                                         it hands over the current one if needed
      -by "Ann"                          who asked for it
      -why "reason"                      show this with it
      -undo                              let it wait its turn again
`,
}

func prioritizeCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var p engine.Priority
	repo := targetFlags(flags)
	flags.StringVar(&p.By, "by", "", "")
	flags.StringVar(&p.Why, "why", "", "")
	flags.BoolVar(&p.Undo, "undo", false, "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("prioritize takes one branch, and flags go first; unexpected argument %q", flags.Arg(1))
	}
	t, err := repo.open()
	if err != nil {
		return err
	}
	return t.Prioritize(ctx, repo.ref, flags.Arg(0), p)
}
