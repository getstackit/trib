package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/host"
)

// projectsVariable has projects to begin with, as name=address, with spaces between them.
const projectsVariable = "TRIB_PROJECTS"

var hostCmd = command{
	name: "host", run: hostCommand,
	help: `  trib host [-addr 127.0.0.1:7337]       look after several projects, with one page for
                                         all; each has its own trib watch, and workers
                                         run the checks
      -dir trib-host                     where to keep its settings and clones
      -connect name                      let people connect accounts on the page, with the
                                         adapter trib-connect-<name>; with -watch, let that
                                         log in to the projects whose addresses are https://
      -update name                       check for releases with trib-update-<name>
      -workers :7338                     also listen for workers for all projects here
                                         with TRIB_WORK_PASSWORD, on a private network
      -pages                             only show the projects in TRIB_PROJECTS, each
                                         with a trib watch that runs elsewhere
      -people name                       with -pages, let people sign in and see the
                                         projects that they have access to
      -public "one two"                  with -people, let anyone look at these projects
                                         without signing in
      -watch                             only run a trib watch for each of the projects in
                                         TRIB_PROJECTS; -addr is where workers connect, and
                                         TRIB_WORK_POOLS can limit which projects they get
      -page http://...                   with -watch, the page of trib host -pages
      -forge-status https://...          with -watch, as for trib watch, with that page's
                                         address in public; needs -land after the --
      -share TRIB_ADAPTER_...            share only adapter variables with this prefix
      -deploys url                       give the rest to the watcher for this exact https://
                                         repository address. With -watch use a project name
      -scale 1-4 -scale-with name        with -workers or -watch, scale TRIB_WORK_PASSWORD's pool
      -- -land ...                       with -watch, flags for each trib watch
`,
}

func hostCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var dir, addr, connect, update, people, public, workers string
	var pages, watch bool
	var page, statusPage, share, deploys, scale, scaleWith string
	var forWatch []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, forWatch = args[:i], args[i+1:]
	}
	flags.BoolVar(&watch, "watch", false, "")
	flags.StringVar(&workers, "workers", "", "")
	flags.StringVar(&page, "page", "", "")
	flags.StringVar(&statusPage, "forge-status", "", "")
	flags.StringVar(&share, "share", "", "")
	flags.StringVar(&deploys, "deploys", "", "")
	flags.StringVar(&scale, "scale", "", "")
	flags.StringVar(&scaleWith, "scale-with", "", "")
	flags.BoolVar(&pages, "pages", false, "")
	flags.StringVar(&dir, "dir", "trib-host", "")
	flags.StringVar(&connect, "connect", "", "")
	flags.StringVar(&update, "update", "", "")
	flags.StringVar(&people, "people", "", "")
	flags.StringVar(&public, "public", "", "")
	flags.StringVar(&addr, "addr", "127.0.0.1:7337", "")
	if err := parse(flags, args); err != nil {
		return err
	}
	token := os.Getenv(host.UpdateTokenVariable)
	if err := os.Unsetenv(host.UpdateTokenVariable); err != nil {
		return err
	}
	if update != "" && (pages || watch) {
		return errors.New("-update needs a combined host")
	}
	if pages && connect != "" {
		return errors.New("-connect doesn't go with -pages, which changes nothing about the projects")
	}
	if people != "" && !pages {
		return errors.New("-people only goes with -pages, since whoever can look at one project could change the others")
	}
	if public != "" && people == "" {
		return errors.New("-public needs -people, for the people who can change something")
	}
	if !watch && (page != "" || statusPage != "" || forWatch != nil) {
		return errors.New("-page, -forge-status and what comes after -- only go with -watch")
	}
	if pages && (share != "" || deploys != "") {
		return errors.New("-share and -deploys don't go with -pages")
	}
	if !watch && deploys != "" && !strings.HasPrefix(deploys, "https://") {
		return errors.New("-deploys needs the exact https:// repository address from the dashboard")
	}
	if watch && pages {
		return errors.New("-watch doesn't go with -pages")
	}
	if (scale != "") != (scaleWith != "") {
		return errors.New("-scale and -scale-with need each other")
	}
	var limits engine.Scale
	if scale != "" {
		if !watch && workers == "" {
			return errors.New("-scale needs -workers or -watch")
		}
		var err error
		limits, err = engine.ParseScale(scale)
		if err != nil {
			return err
		}
	}
	var watching *host.Watching
	if watch {
		watching = &host.Watching{Flags: forWatch, Page: page, StatusPage: statusPage, PagePassword: os.Getenv(engine.PasswordVariable)}
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	connector, err := findAdapter("connect", connect)
	if err != nil {
		return err
	}
	updater, err := findAdapter("update", update)
	if err != nil {
		return err
	}
	signIn, err := findAdapter("people", people)
	if err != nil {
		return err
	}
	pools, set := os.LookupEnv(engine.WorkPoolsVariable)
	if set && pools == "" {
		return fmt.Errorf("set %s to the worker pools or remove it", engine.WorkPoolsVariable)
	}
	h, err := host.Open(host.Options{Updater: updater, UpdateToken: token, Connector: connector, Dir: dir, Password: os.Getenv(engine.PasswordVariable), Out: os.Stdout, Program: program, OnlyPages: pages, People: signIn, Public: strings.Fields(public), Watching: watching,
		Scale: limits, ScaleWith: scaleWith, Shared: share, Deploys: deploys, Workers: workers, PoolPassword: os.Getenv(engine.WorkPasswordVariable), WorkPools: pools})
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, p := range h.Projects() {
		known[p.Name] = true
	}
	for word := range strings.FieldsSeq(os.Getenv(projectsVariable)) {
		name, url, ok := strings.Cut(word, "=")
		if !ok {
			return fmt.Errorf("%s needs name=address for each project, not %q", projectsVariable, word)
		}
		if known[name] {
			continue // what was decided on the page counts
		}
		if err := h.Put(host.Project{Name: name, URL: url}); err != nil {
			return fmt.Errorf("%s: %w", projectsVariable, err)
		}
	}
	if (pages || watch) && len(h.Projects()) == 0 {
		return fmt.Errorf("-pages and -watch need the projects in %s", projectsVariable)
	}
	if watch && deploys != "" && !slices.ContainsFunc(h.Projects(), func(p host.Project) bool { return p.Name == deploys }) {
		return fmt.Errorf("-deploys %s: %s has no project with that name", deploys, projectsVariable)
	}
	if watch || share != "" {
		if names := h.Withheld(); len(names) > 0 {
			fmt.Printf("trib: no project gets %s; name the one that does with -deploys\n", strings.Join(names, ", "))
		}
	}
	return h.Serve(ctx, addr)
}

// findAdapter returns the program for a flag that names an adapter, or nothing without a name.
func findAdapter(kind, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	if !config.ValidName(name) {
		return "", fmt.Errorf("-%s needs the name of an adapter, not %q", kind, name)
	}
	program, err := exec.LookPath("trib-" + kind + "-" + name)
	if err != nil {
		return "", fmt.Errorf("-%s %s: %w", kind, name, err)
	}
	return filepath.Abs(program)
}
