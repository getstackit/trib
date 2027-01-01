package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"runtime"

	"github.com/getstackit/trib/internal/engine"
)

const checksHelp = "      -clean                             start checks from nothing\n      -jobs 2                            limit concurrent checks\n"

type checkOptions struct {
	jobs  int
	clean bool
}

func checkFlags(flags *flag.FlagSet) *checkOptions {
	c := &checkOptions{}
	flags.IntVar(&c.jobs, "jobs", runtime.GOMAXPROCS(0), "") // respects container limits
	flags.BoolVar(&c.clean, "clean", false, "")
	return c
}

func (c *checkOptions) validate() error {
	if c.jobs < 1 {
		return errors.New("-jobs must be at least 1")
	}
	return nil
}

var checkCmd = command{
	name: "check", run: checkCommand, shared: checksHelp,
	help: `  trib check [check ...]                 run these checks on the staged files, or all of
                                         the stage's, without committing; it stops at the
                                         first failure, and trib commit doesn't run again
                                         what passed
      -quiet                             print only on failure
      -stage name                        whose checks to run
      -ref main                          the branch the work is for
`,
}

func checkCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var opts engine.CommitOptions
	var quiet bool
	flags.BoolVar(&quiet, "quiet", false, "")
	checks := checkFlags(flags)
	flags.StringVar(&opts.Stage, "stage", "", "")
	flags.StringVar(&opts.Target, "ref", "main", "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := checks.validate(); err != nil {
		return err
	}
	opts.Only = flags.Args()
	return runCheck(ctx, opts, checks.jobs, checks.clean, quiet)
}

func runCheck(ctx context.Context, opts engine.CommitOptions, jobs int, clean, quiet bool) error {
	var log bytes.Buffer
	var out io.Writer = os.Stdout
	if quiet {
		out = &log
	}
	t, err := engine.Open(".", out, engine.Options{BudgetLocal: true, Jobs: jobs, Clean: clean})
	if err != nil {
		return err
	}
	err = t.Check(ctx, opts)
	if err != nil && quiet {
		_, _ = log.WriteTo(os.Stderr)
	}
	return err
}
