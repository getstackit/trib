package cli

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/getstackit/trib/internal/engine"
)

func workCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var watcher, taking, mostOf, alone, checkUser, with string
	var most int
	jobs := runtime.GOMAXPROCS(0) // which knows of a container's limit
	flags.StringVar(&watcher, "for", "", "")
	flags.StringVar(&taking, "take", "", "")
	flags.IntVar(&most, "most", 0, "")
	flags.StringVar(&mostOf, "most-of", "", "")
	flags.StringVar(&alone, "alone", "", "")
	flags.StringVar(&checkUser, "check-user", "", "")
	flags.StringVar(&with, "with", "", "")
	if err := parse(flags, args); err != nil {
		return err
	}
	var take map[string]int
	if most < 0 {
		return errors.New("-most must be at least 1")
	}
	if taking == "" {
		taking = engine.Other + "=" + strconv.Itoa(max(most, 1))
		if most == 0 {
			taking = engine.Other + "=" + strconv.Itoa(jobs)
		}
	}
	var err error
	if take, err = engine.ParseTake(taking); err != nil {
		return err
	}
	if most == 0 {
		for _, n := range take {
			most += n
		}
	}
	var sharing engine.Sharing
	if mostOf != "" {
		if sharing.MostOf, err = engine.ParseMostOf(mostOf); err != nil {
			return err
		}
	}
	for name := range strings.SplitSeq(alone, ",") {
		if name = strings.TrimSpace(name); name != "" {
			sharing.Alone = append(sharing.Alone, name)
		}
	}
	out := serviceOutput("work")
	t, err := engine.Open(".", out, engine.Options{Jobs: jobs, CheckUser: checkUser, With: strings.Fields(with)})
	if err != nil {
		return err
	}
	ctx, closing := closing(ctx)
	defer offerProfiles(t, "work", out)()
	return t.Work(ctx, closing, watcher, os.Getenv(engine.WorkPasswordVariable), take, most, sharing)
}

// closing returns a context that is cancelled when somebody asks this program to stop, and one
// that is cancelled when they ask again, or when ctx is.
func closing(ctx context.Context) (now, soon context.Context) {
	now, stopNow := context.WithCancel(ctx)
	soon, stopSoon := context.WithCancel(now)
	asked := make(chan os.Signal, 2)
	signal.Notify(asked, syscall.SIGTERM)
	go func() {
		<-asked
		stopSoon()
		<-asked
		stopNow()
	}()
	return now, soon
}
