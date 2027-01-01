package cli

import (
	"context"
	"flag"
	"io"
	"runtime"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/tui"
)

var tuiCmd = command{
	name: "tui", run: tuiCommand, shared: refHelp + localHelp,
	help: `  trib tui                               follow the queue, checks and workers in a terminal
      -demo                              explore sample data without opening a repository
`,
}

func tuiCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	ref := flags.String("ref", "main", "")
	local := flags.Bool("local", false, "")
	demo := flags.Bool("demo", false, "")
	if err := parse(flags, args); err != nil {
		return err
	}
	if *demo {
		return tui.Demo(ctx)
	}
	t, err := engine.Open(".", io.Discard, engine.Options{Jobs: runtime.NumCPU(), Local: *local})
	if err != nil {
		return err
	}
	return tui.Run(ctx, func(ctx context.Context) (*engine.Snapshot, error) {
		return t.Snapshot(ctx, *ref)
	})
}
