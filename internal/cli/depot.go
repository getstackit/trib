package cli

import (
	"context"
	"errors"
	"flag"
	"os"

	"github.com/getstackit/trib/internal/depot"
)

func depotCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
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
