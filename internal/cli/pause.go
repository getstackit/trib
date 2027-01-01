package cli

import (
	"context"
	"flag"
	"fmt"

	"github.com/getstackit/trib/internal/engine"
)

var pauseCmd = command{
	name: "pause", run: pauseCommand,
	help: `  trib pause [-ref main]                 land nothing until trib resume, only if a person
                                         asked for that; work can still be handed over,
                                         checks that run finish, and hotfixes go through
      -new                               take no new work but land what is in line
      -landing                           stop landing work (the default); combine with
                                         -new to pause both
      -by "Ann"                          who asked for it
      -why "reason"                      show this to everybody who waits
`,
}

var resumeCmd = command{
	name: "resume", run: pauseCommand,
	help: `  trib resume [-ref main]                end what trib pause began, only if a person asked
                                         for that
      -landing                           resume only landing work
      -new                               resume only taking new work
      -by "Ann"                          who asked for it
      -why "reason"                      record why work resumed
`,
}

// pauseCommand is both trib pause and trib resume.
func pauseCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var opts engine.PauseOptions
	repo := targetFlags(flags)
	flags.BoolVar(&opts.Landing, "landing", false, "")
	flags.BoolVar(&opts.New, "new", false, "")
	flags.StringVar(&opts.By, "by", "", "")
	flags.StringVar(&opts.Why, "why", "", "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("%s takes only flags; unexpected argument %q", flags.Name(), flags.Arg(0))
	}
	t, err := repo.open()
	if err != nil {
		return err
	}
	resume := flags.Name() == "resume"
	if !opts.Landing && !opts.New {
		opts.Landing, opts.New = true, resume
	}
	if resume {
		return t.Resume(ctx, repo.ref, opts)
	}
	return t.Pause(ctx, repo.ref, opts)
}
