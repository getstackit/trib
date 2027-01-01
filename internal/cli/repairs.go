package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

var failuresCmd = command{
	name: "failures", run: repairCommand,
	help: `  trib failures [-ref main] [-json]      show handed-back work and who has it
`,
}

var claimCmd = command{
	name: "claim", run: repairCommand,
	help: `  trib claim [-ref main] [-json] branch  take or renew a repair
      -next                              take an available check failure or conflict
                                         instead of naming a branch
      -by name                           identify this person or agent session
      -for 30m                           how long to keep it, at most 24h
`,
}

var releaseCmd = command{
	name: "release", run: repairCommand,
	help: `  trib release [-ref main] [-json] branch
                                         give up your claim on a repair
      -by name                           the name used to claim it
`,
}

func repairCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	repo := targetFlags(flags)
	var asJSON bool
	flags.BoolVar(&asJSON, "json", false, "")
	list := flags.Name() == "failures"
	opts := engine.RepairOptions{Release: flags.Name() == "release", Duration: engine.RepairTime}
	if !list {
		flags.StringVar(&opts.By, "by", "", "")
	}
	if flags.Name() == "claim" {
		flags.BoolVar(&opts.Next, "next", false, "")
		flags.DurationVar(&opts.Duration, "for", engine.RepairTime, "")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if list || opts.Next {
		if flags.NArg() != 0 {
			return errors.New("unexpected branch name")
		}
	} else if flags.NArg() != 1 {
		return fmt.Errorf("%s needs one branch name", flags.Name())
	}
	opts.Branch = flags.Arg(0)
	t, err := repo.open()
	if err != nil {
		return err
	}
	if list {
		failures, err := t.Failures(ctx, repo.ref)
		if err != nil {
			return err
		}
		if asJSON {
			return writeJSON(os.Stdout, failures)
		}
		if len(failures) == 0 {
			fmt.Fprintln(os.Stdout, "nothing handed back")
		}
		for _, req := range failures {
			writeRepair(os.Stdout, req)
		}
		return nil
	}
	req, err := t.ChangeRepair(ctx, repo.ref, opts)
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(os.Stdout, req)
	}
	writeRepair(os.Stdout, req)
	return nil
}

func writeRepair(w io.Writer, req engine.Request) {
	c := req.Repair
	state := "available"
	if !c.Available {
		state = c.Owner + " until " + c.Until.Format(time.RFC3339)
	} else if c.Owner != "" {
		state += " (expired for " + c.Owner + ")"
	}
	fmt.Fprintf(w, "%s %s  %s  %s\n", req.Branch, short(req.SHA), state, req.Why)
}
