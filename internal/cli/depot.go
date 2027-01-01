package cli

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/exec"

	"github.com/getstackit/trib/internal/depot"
)

var depotCmd = command{
	name: "depot", run: depotCommand,
	help: `  trib depot -dir path                   share build outputs on a private network
      -addr 127.0.0.1:7339               listen here
      -size-gib 40                       limit stored outputs to this many GiB
      build -out path -key toolchain     reuse one build output, or build it locally
                                         with the command following --
`,
}

func depotCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	if len(args) > 0 && args[0] == "build" {
		return depotBuild(ctx, flags, args[1:])
	}
	addr := flags.String("addr", "127.0.0.1:7339", "")
	dir := flags.String("dir", "", "")
	size := flags.Int64("size-gib", 40, "")
	if err := parse(flags, args); err != nil {
		return err
	}
	if *size <= 0 || *size >= 1<<33 {
		return errors.New("invalid -size-gib")
	}
	return depot.Serve(ctx, *addr, *dir, os.Getenv(depot.Password), *size<<30)
}

func depotBuild(ctx context.Context, flags *flag.FlagSet, args []string) error {
	key := flags.String("key", "", "")
	out := flags.String("out", "", "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *key == "" || *out == "" || flags.NArg() == 0 {
		return errors.New("usage: trib depot build -key toolchain -out path -- command [args...]")
	}
	store := depot.Open(os.Getenv(depot.Address), os.Getenv(depot.Token))
	return depot.Build(ctx, store, *key, *out, flags.Args(), func() error {
		cmd := exec.CommandContext(ctx, flags.Arg(0), flags.Args()[1:]...)
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		return cmd.Run()
	})
}
