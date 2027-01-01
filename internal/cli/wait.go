package cli

import (
	"errors"
	"flag"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

func waitLimit(flags *flag.FlagSet) *engine.WaitOptions {
	w := &engine.WaitOptions{Interval: 3 * time.Second}
	flags.DurationVar(&w.Timeout, "wait", 0, "")
	return w
}

func waitFlags(flags *flag.FlagSet) *engine.WaitOptions {
	w := waitLimit(flags)
	flags.BoolVar(&w.NoWait, "no-wait", false, "")
	return w
}

func validateWait(w *engine.WaitOptions) error {
	if w.Timeout < 0 {
		return errors.New("-wait needs a nonnegative duration")
	}
	if w.Timeout > 0 && w.NoWait {
		return errors.New("-wait can't go with -no-wait")
	}
	return nil
}
