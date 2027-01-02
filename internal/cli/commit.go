package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/getstackit/trib/internal/engine"
)

type messages []string

func (m *messages) String() string     { return "" }
func (m *messages) Set(s string) error { *m = append(*m, s); return nil }

var commitCmd = command{
	name: "commit", run: commitCommand, shared: checksHelp,
	help: `  trib commit [-stage name] -m message   check the staged files, then commit
                                         them with the evidence attached; stops at the
                                         first failure, and run again shows the rest
      -shadow                            record predicted inputs for evidence -stats
      -ref main                          the branch the work is for; it stops if the
                                         work conflicts with that, and warns about
                                         conflicts with others' work
      -wait 9m                           stop waiting after this long, with exit
                                         status 3; the checks go on, and the same
                                         command waits for them and commits
      -skip test,soak -why "reason"      leave these checks out, for a hotfix that can't
                                         wait for them; they run after it has landed
`,
}

func commitCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var msgs messages
	var opts engine.CommitOptions
	var worker bool
	wait := waitLimit(flags)
	checks := checkFlags(flags)
	flags.StringVar(&opts.Stage, "stage", "", "")
	flags.StringVar(&opts.Target, "ref", "main", "")
	flags.BoolVar(&opts.Shadow, "shadow", os.Getenv("TRIB_SHADOW") == "1", "")
	flags.Var(&msgs, "m", "")
	flags.StringVar(&opts.Skip, "skip", "", "")
	flags.StringVar(&opts.Why, "why", "", "")
	flags.BoolVar(&worker, "worker", false, "") // for trib itself, see steps.go
	if err := parse(flags, args); err != nil {
		return err
	}
	if err := validateWait(wait); err != nil {
		return err
	}
	if err := checks.validate(); err != nil {
		return err
	}
	t, err := engine.Open(".", os.Stdout, engine.Options{BudgetLocal: true, Jobs: checks.jobs, Clean: checks.clean})
	if err != nil {
		return err
	}
	if worker {
		return t.CheckStaged(ctx, opts)
	}
	if len(msgs) == 0 {
		return errors.New("commit needs a message, with -m")
	}
	var gitArgs []string
	for _, m := range msgs {
		gitArgs = append(gitArgs, "-m", m)
	}
	opts.Title, _, _ = strings.Cut(strings.TrimSpace(msgs[0]), "\n")
	return t.CommitInSteps(ctx, opts, gitArgs, wait.Timeout, func() *exec.Cmd {
		self, err := os.Executable()
		if err != nil {
			self = os.Args[0]
		}
		return exec.Command(self, "commit", "-worker", fmt.Sprintf("-shadow=%t", opts.Shadow), "-stage", opts.Stage, "-jobs", strconv.Itoa(checks.jobs), fmt.Sprintf("-clean=%t", checks.clean), "-skip", opts.Skip, "-why", opts.Why, "-ref", opts.Target)
	})
}
