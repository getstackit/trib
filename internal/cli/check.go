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

func checkCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var opts engine.CommitOptions
	var clean, quiet bool
	flags.BoolVar(&quiet, "quiet", false, "")
	jobs := runtime.GOMAXPROCS(0)
	flags.StringVar(&opts.Stage, "stage", "", "")
	flags.StringVar(&opts.Target, "ref", "main", "")
	flags.BoolVar(&clean, "clean", false, "")
	flags.IntVar(&jobs, "jobs", jobs, "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if jobs < 1 {
		return errors.New("-jobs must be at least 1")
	}
	opts.Only = flags.Args()
	return runCheck(ctx, opts, jobs, clean, quiet)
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
