package cli

import (
	"context"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"time"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/server"
)

func verifyCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var statusURL string
	var stage, checkUser, workers, page, scale, scaleWith string
	var ahead, landing, reverting, quarantining, clean, managed, hosted bool
	var drain, every, cleanEvery time.Duration
	aheadMin := engine.DefaultAheadMin
	splitConcurrency, batch := 1, engine.DefaultBatch
	jobs := runtime.GOMAXPROCS(0) // which knows of a container's limit
	if flags.Name() == "watch" {
		flags.BoolVar(&hosted, "hosted", false, "") // combined trib host only
		flags.IntVar(&aheadMin, "ahead-min", aheadMin, "")
		flags.BoolVar(&ahead, "ahead", false, "")
		flags.IntVar(&batch, "batch", batch, "")
		flags.IntVar(&splitConcurrency, "split-concurrency", splitConcurrency, "")
		flags.DurationVar(&drain, "drain", 0, "")
		flags.StringVar(&statusURL, "forge-status", "", "")
		flags.DurationVar(&every, "every", 10*time.Second, "")
		flags.DurationVar(&cleanEvery, "clean-every", time.Hour, "")
		flags.BoolVar(&landing, "land", false, "")
		flags.BoolVar(&managed, "managed", false, "")
		flags.BoolVar(&reverting, "revert", false, "")
		flags.BoolVar(&quarantining, "quarantine", false, "")
		flags.StringVar(&checkUser, "check-user", "", "")
		flags.StringVar(&page, "page", "", "")
		flags.StringVar(&workers, "workers", "", "")
		flags.StringVar(&scale, "scale", "", "")
		flags.StringVar(&scaleWith, "scale-with", "", "")
	}
	flags.BoolVar(&clean, "clean", false, "")
	flags.IntVar(&jobs, "jobs", jobs, "")
	repo := repositoryFlags(flags)
	flags.StringVar(&stage, "stage", "", "")
	if err := parse(flags, args); err != nil {
		return err
	}
	if flags.Name() == "watch" && every <= 0 {
		return errors.New("-every must be more than zero")
	}
	if jobs < 1 {
		return errors.New("-jobs must be at least 1")
	}
	if landing && repo.local {
		return errors.New("-land needs a remote, so it can't go with -local")
	}

	if ahead && (!landing || workers == "") {
		return errors.New("-ahead needs -land and -workers")
	}
	if aheadMin < 1 {
		return errors.New("-ahead-min must be at least 1")
	}
	if batch < 0 {
		return errors.New("-batch must be zero or more")
	}
	if batch == 0 {
		batch = -1
	}
	if splitConcurrency < 1 {
		return errors.New("-split-concurrency must be at least 1")
	}
	if splitConcurrency > 1 && !landing {
		return errors.New("-split-concurrency needs -land")
	}
	if drain < 0 {
		return errors.New("-drain needs a nonnegative duration")
	}
	if reverting && !landing {
		return errors.New("-revert needs -land")
	}
	if quarantining && !landing {
		return errors.New("-quarantine needs -land")
	}

	out := serviceOutput(flags.Name())
	dir := "."
	if managed {
		if repo.local {
			return errors.New("-managed needs origin, so it can't go with -local")
		}
		watcher, lock, err := managedWatcher(ctx, dir)
		if err != nil {
			return err
		}
		defer lock.Close()
		dir = watcher
	}
	t, err := engine.Open(dir, out, engine.Options{
		BudgetLocal: flags.Name() != "watch", Jobs: jobs, SplitConcurrency: splitConcurrency, Batch: batch, Ahead: ahead, AheadMin: aheadMin, CheckUser: checkUser, Local: repo.local, Revert: reverting,
		Quarantine: quarantining, Clean: clean, CleanEvery: cleanEvery, Drain: drain,
	})
	if err != nil {
		return err
	}
	if workers != "" {
		var setup http.Handler
		if hosted {
			setup = server.FirstCheck(t, os.Getenv(engine.SecretProjectVariable), os.Getenv(engine.PasswordVariable))
		}
		if err := t.Workers(workers, os.Getenv(engine.WorkPasswordVariable), setup); err != nil {
			return err
		}
	}
	if (scale != "") != (scaleWith != "") {
		return errors.New("-scale and -scale-with need each other")
	}
	if scale != "" {
		limits, err := engine.ParseScale(scale)
		if err != nil {
			return err
		}
		if err := t.Scale(scaleWith, limits); err != nil {
			return err
		}
	}
	if page != "" {
		if repo.local || stage != "" {
			return errors.New("-page can't go with -local or -stage")
		}
		if err = t.WatchPage(page, os.Getenv(engine.PasswordVariable)); err != nil {
			return err
		}
	}
	if flags.Name() == "run" {
		return t.Run(ctx, repo.ref, stage)
	}
	if statusURL != "" {
		u, err := url.Parse(statusURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || !landing {
			return errors.New("-forge-status needs -land and an HTTPS dashboard URL without credentials")
		}
		t.ForgeStatusURL = statusURL
	}
	defer offerProfiles(t, "watch", out)()
	return t.Watch(ctx, repo.ref, stage, every, landing)
}

func serviceOutput(command string) io.Writer {
	if os.Getenv("TRIB_LOG_FORMAT") == "json" {
		switch command {
		case "watch":
			return engine.ServiceOutput(os.Stdout, "watcher")
		case "work":
			return engine.ServiceOutput(os.Stdout, "worker")
		}
	}
	return os.Stdout
}
