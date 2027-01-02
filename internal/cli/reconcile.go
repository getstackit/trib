package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/getstackit/trib/internal/engine"
)

var reconcileCmd = command{
	name: "reconcile", run: reconcileCommand, shared: localHelp,
	help: `  trib reconcile [-ref main] [-json] [branch ...]
                                         refresh the queue and show local tips and their
                                         pending ancestors. Defaults to the current branch.
      -scope name [-wait 90s]            follow a task across branches and checkouts
`,
}

func reconcileCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	repo := repositoryFlags(flags)
	scope := flags.String("scope", "", "")
	wait := flags.Duration("wait", 0, "")
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if err := checkNames(flags); err != nil {
		return err
	}
	if *scope != "" && flags.NArg() != 0 || *wait != 0 && *scope == "" || *wait < 0 {
		return errors.New("use -scope name without branches and optionally -wait 90s")
	}
	reader, err := repo.reader()
	if err != nil {
		return err
	}
	var rows []engine.BranchProgress
	if *scope != "" {
		rows, err = reader.ReconcileScope(ctx, repo.ref, *scope, *wait)
	} else {
		rows, err = reader.Reconcile(ctx, repo.ref, flags.Args())
	}
	if err != nil && len(rows) == 0 {
		return err
	}
	if *asJSON {
		if e := writeJSON(os.Stdout, rows); e != nil {
			return e
		}
		return err
	}
	for _, row := range rows {
		fmt.Printf("%-13s %s %s\n", engine.QueueState(row.State).Text(), short(row.SHA), row.Branch)
		if row.Why != "" {
			fmt.Println("  " + row.Why)
		}
		if row.Next != "" {
			fmt.Println("  " + row.Next)
		}
	}
	return err
}
