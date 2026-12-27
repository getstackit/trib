package cli

import (
	"context"
	"errors"
	"flag"
	"os"
	"runtime"

	"github.com/getstackit/trib/internal/engine"
)

func checkCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var opts engine.CommitOptions
	var clean bool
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
	t, err := engine.Open(".", os.Stdout, engine.Options{BudgetLocal: true, Jobs: jobs, Clean: clean})
	if err != nil {
		return err
	}
	return t.Check(ctx, opts)
}
