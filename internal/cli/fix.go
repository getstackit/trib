package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

var fixCmd = command{
	name: "fix", run: fixCommand,
	help: `  trib fix [-ref main] name              send one available repair to trib-fix-name
      -dry-run                           show what would be sent without claiming it
      -watch                             keep looking for repairs
      -every 1m                          how often to look with -watch
      -limit 2                           most dispatches per branch in 24h
`,
}

func fixCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	repo := targetFlags(flags)
	var opts engine.FixOptions
	var watch bool
	var every time.Duration
	flags.BoolVar(&opts.Preview, "dry-run", false, "")
	flags.IntVar(&opts.Limit, "limit", 2, "")
	flags.BoolVar(&watch, "watch", false, "")
	flags.DurationVar(&every, "every", time.Minute, "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || every < time.Second || watch && opts.Preview {
		return errors.New("give one fixer name, -every of at least 1s, and only one of -watch and -dry-run")
	}
	opts.Adapter = flags.Arg(0)
	if err := opts.Validate(); err != nil {
		return err
	}
	t, err := repo.open()
	if err != nil {
		return err
	}
	for {
		err = t.FixNext(ctx, repo.ref, opts)
		if !watch {
			if errors.Is(err, engine.ErrNoRepair) {
				fmt.Fprintln(os.Stdout, "no available work for a fixer")
				return nil
			}
			return err
		}
		if err != nil && !errors.Is(err, engine.ErrNoRepair) {
			fmt.Fprintln(os.Stderr, err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(every):
		}
	}
}
