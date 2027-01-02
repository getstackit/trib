// Package cli parses TRIB commands and maps their results to exit codes.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/getstackit/trib/internal/depot"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/skills"
)

func Main() {
	if len(os.Args) >= 4 && os.Args[1] == depot.Runner {
		os.Exit(depot.RunCheck(context.Background(), os.Args[2], os.Args[3:]))
	}
	// A worker that is told to stop finishes what it has first, see closing.
	signals := []os.Signal{os.Interrupt}
	if len(os.Args) < 2 || os.Args[1] != "work" {
		signals = append(signals, syscall.SIGTERM)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "land", "start", "commit", "reconcile", "failures", "status", "doctor":
			restartAgent()
		}
	}
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if code := exitCode(err); code != 0 {
		fmt.Fprintln(os.Stderr, "trib:", err)
		os.Exit(code)
	}
}

// exitCode distinguishes an unsuccessful result (1) from an error running
// the command (2) and work that continues after the caller stops waiting (3).
func exitCode(err error) int {
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if _, ok := errors.AsType[engine.RejectionError](err); ok {
		return 1
	}
	if _, ok := errors.AsType[engine.PendingError](err); ok {
		return 3
	}
	return 2
}

type command struct {
	name, help, shared string
	run                func(context.Context, *flag.FlagSet, []string) error
}

func (c command) usage() string { return c.help + c.shared }

var commands = []command{
	initCmd,
	doctorCmd,
	startCmd,
	dropCmd,
	commitCmd,
	checkCmd,
	landCmd,
	prioritizeCmd,
	fixCmd,
	failuresCmd,
	claimCmd,
	releaseCmd,
	pauseCmd,
	resumeCmd,
	hotfixCmd,
	runCmd,
	watchCmd,
	depotCmd,
	workCmd,
	reconcileCmd,
	whoCmd,
	tuiCmd,
	statusCmd,
	impactCmd,
	conflictsCmd,
	cleanupCmd,
	eventsCmd,
	evidenceCmd,
	explainCmd,
	promoteCmd,
	releasesCmd,
	timesCmd,
	testsCmd,
	bottlenecksCmd,
	adapterCmd,
	hookCmd,
	serveCmd,
	hostCmd,
	profileCmd,
	guardCmd,
	agentCmd,
	skillCmd,
	versionCmd,
}

var usage = overview()

func overview() string {
	var b strings.Builder
	b.WriteString(`trib verifies commits and marks how far verification has got.

To get work onto main, make a branch and stage your changes, then run
  trib commit -m "what it does"
  trib land

The docs are at https://getstackit.github.io/trib/, and for agents as plain text at
https://getstackit.github.io/trib/llms.txt

`)
	for _, cmd := range commands {
		b.WriteString(cmd.help)
	}
	b.WriteString(`
If there is a remote named origin, trib uses its branch and its tags, and
pushes the tags it moves. Add -local to use only this repository.
Without -stage, trib uses the first stage in trib.yaml.
Checks start from the files that git ignores in their own last run. Add -clean to
check, commit, run or watch to start from nothing.
They run as many checks at once as the machine has cores. Add -jobs 2 to run fewer, if the
checks keep all cores busy themselves.
Only trib init asks questions. Exit status is 1 if a check failed
or work was handed back, 2 if trib couldn't get an answer, and 3 if checks
are still running or work is still queued.
`)
	return b.String()
}

func run(ctx context.Context, args []string, help io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || (args[0] == "help" && len(args) == 1) {
		fmt.Fprint(help, usage)
		return nil
	}
	if args[0] == "--version" {
		args = []string{"version"}
	}
	if args[0] == "help" {
		if len(args) != 2 {
			return errors.New("usage: trib help [command]")
		}
		args = []string{args[1], "--help"}
	}
	for _, cmd := range commands {
		if cmd.name != args[0] {
			continue
		}
		flags := flag.NewFlagSet(cmd.name, flag.ContinueOnError)
		flags.Usage = func() { fmt.Fprint(flags.Output(), cmd.usage()) }
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Fprint(help, cmd.usage())
			return nil
		}
		return cmd.run(ctx, flags, args[1:])
	}
	return fmt.Errorf("unknown command %q, see trib help", args[0])
}

func parse(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return nil
}

var skillCmd = command{
	name: "skill", run: skillCommand,
	help: `  trib skill                             print a skill for coding agents, as SKILL.md
`,
}

func skillCommand(_ context.Context, flags *flag.FlagSet, args []string) error {
	if err := parse(flags, args); err != nil {
		return err
	}
	fmt.Print(skills.Trib)
	return nil
}
