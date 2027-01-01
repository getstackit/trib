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

func inspectCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var addr, only, people, forge string
	var asJSON, compact, follow, hosted bool
	var last int
	var filter eventFilter
	var since time.Duration
	switch flags.Name() {
	case "serve":
		flags.StringVar(&addr, "addr", "127.0.0.1:7337", "")
		flags.StringVar(&forge, "hosted-forge", "", "")
		flags.StringVar(&people, "people", "", "")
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
		if flags.Name() == "explain" {
			flags.BoolVar(&compact, "compact", false, "")
			flags.StringVar(&only, "only", "", "")
		}
	}
	repo := repositoryFlags(flags)
	if err := parse(flags, args); err != nil {
		return err
	}
	if people != "" && !config.ValidName(people) {
		return fmt.Errorf("-people needs the name of an adapter, not %q", people)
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
		return server.Serve(ctx, t, os.Stdout, repo.ref, addr, os.Getenv(engine.PasswordVariable), people, hosted)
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
