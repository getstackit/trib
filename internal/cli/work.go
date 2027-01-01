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

var workCmd = command{
	name: "work", run: workCommand,
	help: `  trib work -for http://...:7338         run checks for the trib watch at that address, in a
                                         clone or an empty repository; it fetches from there;
                                         for a host with -watch or -workers, all projects
      -take fast=4,soak=3                how many checks of which stages to run at once;
                                         other=1 is for the rest, and all if left out;
                                         release=1 takes only the steps of deployments
      -most 5                            how many at once in all
      -most-of one=1,two=2               how many at once of these projects, if there are
                                         several; no limit of their own for the others
      -alone one,two                     never run checks of these projects while those of
                                         another one run here
      -check-user name                   as for trib watch
      -with "mise exec --"               run each check through this command, which gives
                                         it the tools that the project asks for
`,
}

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
	self, _ := os.Executable()
	t, err := engine.Open(".", out, engine.Options{PackRunner: self, Jobs: jobs, CheckUser: checkUser, With: strings.Fields(with)})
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
