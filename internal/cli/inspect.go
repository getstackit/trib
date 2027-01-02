package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/server"
)

var statusCmd = command{
	name: "status", run: inspectCommand, shared: localHelp,
	help: `  trib status [-ref main] [-json]        show each stage's tag, what's missing,
                                         what is being checked, what is waiting and
                                         what is being worked on
`,
}

var conflictsCmd = command{
	name: "conflicts", run: inspectCommand, shared: localHelp,
	help: `  trib conflicts [-ref main] [-json]     preview HEAD against the target and other
                                         branches, showing conflicts and shared files
`,
}

var eventsCmd = command{
	name: "events", run: inspectCommand, shared: localHelp,
	help: `  trib events [-ref main] [-json]        show what happened, oldest first: work, checks,
                                         landings, tags and promotions
      -work branch, -stage name          only events naming this work or stage
      -run id, -landing id               only events naming this run or landing
      -kind kind, -reason reason         match the names in EVENTS.md
      -by name                           author or actor
      -failed                            only failures and work handed back
      -since 2h                          start this far back
      -n 50                              how many of the last matching events
      -follow                            keep showing them as they happen; with the page's
                                         address in TRIB_PAGE, it listens there
`,
}

var explainCmd = command{
	name: "explain", run: inspectCommand, shared: localHelp,
	help: `  trib explain [-ref main] [-json]       show all there is to know about what is
                                         broken or was handed back: the output, the
                                         suspects and how to reproduce it
      -compact                           print a JSON array with up to 2 KiB per break
      -only name                         leave out all that isn't about that branch
                                         or commit
`,
}

var timesCmd = command{
	name: "times", run: inspectCommand, shared: localHelp,
	help: `  trib times [-ref main]                 show how long recent checks took, how long work
                                         waited to land and what was broken
      -compare BEFORE AFTER              compare two finished landing runs by ID
      -json                              include the watcher build and checks run per landing
`,
}

var serveCmd = command{
	name: "serve", run: inspectCommand, shared: refHelp + localHelp,
	help: `  trib serve [-addr 127.0.0.1:7337]      show the same on a web page; to let other
                                         machines in, set TRIB_PASSWORD
      -people name                       let people sign in with their own account, with
                                         the adapter trib-people-<name>
      -public                            with -people, let anyone look without signing in
`,
}

func inspectCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var addr, only, people, forge string
	var compare bool
	var asJSON, compact, follow, public, hosted bool
	var last int
	var filter eventFilter
	var since time.Duration
	switch flags.Name() {
	case "serve":
		flags.StringVar(&addr, "addr", "127.0.0.1:7337", "")
		flags.StringVar(&forge, "hosted-forge", "", "")
		flags.StringVar(&people, "people", "", "")
		flags.BoolVar(&public, "public", false, "")
		flags.BoolVar(&hosted, "hosted", false, "") // for trib host, which has other projects two levels up
	case "events":
		flags.BoolVar(&asJSON, "json", false, "")
		flags.BoolVar(&follow, "follow", false, "")
		flags.IntVar(&last, "n", 50, "")
		flags.StringVar(&filter.work, "work", "", "")
		flags.StringVar(&filter.run, "run", "", "")
		flags.StringVar(&filter.stage, "stage", "", "")
		flags.StringVar(&filter.kind, "kind", "", "")
		flags.StringVar(&filter.reason, "reason", "", "")
		flags.StringVar(&filter.by, "by", "", "")
		flags.StringVar(&filter.landing, "landing", "", "")
		flags.BoolVar(&filter.failed, "failed", false, "")
		flags.DurationVar(&since, "since", 0, "")
	case "status", "conflicts", "explain", "times":
		flags.BoolVar(&asJSON, "json", false, "")
		if flags.Name() == "times" {
			flags.BoolVar(&compare, "compare", false, "")
		}
		if flags.Name() == "explain" {
			flags.BoolVar(&compact, "compact", false, "")
			flags.StringVar(&only, "only", "", "")
		}
	}
	repo := repositoryFlags(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if compare {
		if flags.NArg() != 2 {
			return errors.New("use trib times -compare BEFORE AFTER with two run IDs")
		}
		t, err := repo.open()
		if err != nil {
			return err
		}
		return t.StreamEvents(ctx, repo.ref, 0, func(events []engine.Event) error { return compareRuns(os.Stdout, events, flags.Args(), asJSON) })
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if people != "" && !config.ValidName(people) {
		return fmt.Errorf("-people needs the name of an adapter, not %q", people)
	}
	if public && people == "" {
		return errors.New("-public needs -people, for the people who can change something")
	}
	if last < 0 {
		return errors.New("-n can't be less than zero")
	}
	if since < 0 {
		return errors.New("-since can't be less than zero")
	}
	if since > 0 {
		filter.from = time.Now().Add(-since)
	}
	t, err := repo.open()
	if err != nil {
		return err
	}
	switch flags.Name() {
	case "conflicts":
		preview, err := t.Conflicts(ctx, repo.ref)
		if err != nil {
			return err
		}
		return writeConflicts(os.Stdout, preview, asJSON)
	case "explain":
		explanation, err := t.Explain(ctx, repo.ref, only)
		if err != nil {
			return err
		}
		if compact {
			return json.NewEncoder(os.Stdout).Encode(explanation.Cards())
		}
		return writeExplanation(os.Stdout, explanation, only, asJSON)
	case "events":
		var every time.Duration
		if follow {
			every = 3 * time.Second
		}
		t.NewsFrom(os.Getenv(engine.PageVariable), os.Getenv(engine.NewsTokenVariable))
		return t.StreamEvents(ctx, repo.ref, every, filter.printer(os.Stdout, repo.ref, last, asJSON, follow))
	case "serve":
		if forge != "" && (!hosted || !config.ValidName(forge)) {
			return errors.New("-hosted-forge needs -hosted and the name of an adapter")
		}
		t.ConnectedForge = forge
		defer offerProfiles(t, "serve", os.Stdout)()
		return server.Serve(ctx, t, os.Stdout, repo.ref, addr, os.Getenv(engine.PasswordVariable), people, public, hosted)
	case "times":
		snapshot, err := t.Snapshot(ctx, repo.ref)
		if err != nil {
			return err
		}
		if asJSON {
			return writeTimesJSON(os.Stdout, snapshot)
		}
		return writeTimes(os.Stdout, snapshot)
	default:
		snapshot, err := t.Status(ctx, repo.ref)
		if err != nil {
			return err
		}
		if asJSON {
			return writeJSON(os.Stdout, snapshot)
		}
		if local := engine.LocalChecks(); local != "" {
			fmt.Println(local)
		}
		return writeStatus(os.Stdout, snapshot)
	}
}
