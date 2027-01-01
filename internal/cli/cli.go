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

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/skills"
)

func Main() {
	// A worker that is told to stop finishes what it has first, see closing.
	signals := []os.Signal{os.Interrupt}
	if len(os.Args) < 2 || os.Args[1] != "work" {
		signals = append(signals, syscall.SIGTERM)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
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
	name, help string
	run        func(context.Context, *flag.FlagSet, []string) error
}

func (c command) usage() string {
	const local = "      -local                             use only this repository\n"
	const checks = "      -clean                             start checks from nothing\n      -jobs 2                            limit concurrent checks\n"
	const ref = "      -ref main                          select the target branch\n"
	switch c.name {
	case "commit", "check":
		return c.help + checks
	case "run":
		return c.help + checks + local
	case "watch":
		return c.help + ref + "      -stage name                        follow a single stage\n" + checks + local
	case "start", "drop", "cleanup":
		return c.help + ref
	case "promote", "releases", "serve", "tui", "adapter", "hook":
		return c.help + ref + local
	case "reconcile", "status", "impact", "conflicts", "explain", "times", "tests", "bottlenecks", "events", "evidence":
		return c.help + local
	}
	return c.help
}

var commands = []command{
	{"init", `  trib init                              choose checks and where to keep them in a
                                         terminal, or draft project files in a script
      -interactive                       ask even with flags or redirected input
      -plain                             use line prompts without terminal controls
      -interactive=false                 draft project files without prompting
      -dry-run                           preview files without writing them
      -local                             draft checks for trib check and trib commit
                                         in this clone, shared by its worktrees
      -shared                            for a project that joins a running trib: its
                                         workers have none of the project's tools, no
                                         database and little memory
      -split-mise task                   separate the dependencies of an aggregate
      -mise task[,task...]               choose mise tasks instead of detecting checks.
                                         Repeat for separate checks. Tasks in one flag
                                         run in order in the same checkout.
`, initCommand},
	{"doctor", `  trib doctor [-ref main]                say whether the project is ready to land work: its
                                         settings, hooks, the forge and the watcher
`, doctorCommand},
	{"start", `  trib start "what it is"                show that work on the current branch has begun,
                                         before there is anything to push
`, branchCommand},
	{"drop", `  trib drop                              stop showing it, if it won't land; its commits
                                         stay, and pushing another brings it back
`, branchCommand},
	{"commit", `  trib commit [-stage name] -m message   check the staged files, then commit
                                         them with the evidence attached; stops at the
                                         first failure, and run again shows the rest
      -shadow                            record predicted inputs for evidence -stats
      -ref main                          the branch the work is for; it stops if the
                                         work conflicts with that, and warns about
                                         conflicts with others' work
      -wait 90s                          stop waiting after this long, with exit
                                         status 3; the checks go on, and the same
                                         command waits for them and commits
      -skip test,soak -why "reason"      leave these checks out, for a hotfix that can't
                                         wait for them; they run after it has landed
`, commitCommand},
	{"check", `  trib check [check ...]                 run these checks on the staged files, or all of
                                         the stage's, without committing; it stops at the
                                         first failure, and trib commit doesn't run again
                                         what passed
      -quiet                             print only on failure
      -stage name                        whose checks to run
      -ref main                          the branch the work is for
`, checkCommand},
	{"land", `  trib land [-ref main] [-m title]       hand over the current branch to be merged
                                         into main, and say where it is in line; go on
                                         with other work meanwhile, and the next trib
                                         command says if it was handed back
      -wait 90s                          wait this long for it to land; exit status 3
                                         means that it is still queued
      -again                             hand over the same commits once more after they
                                         were handed back, or although they conflict
                                         with main
      -with-below                        land the branches that it is built on with it,
                                         although nobody handed those over; without this
                                         it names them and stops
      -heal TOP [-dry-run]               restack and resubmit your queued branches up
                                         to TOP after fixing this returned parent
      --stack                            land the whole stack below this branch at once,
                                         and wait for that
      --stack --dry-run                  show its members and what is missing
      --stack --resume PR                resume a combined PR from any clone
      --stack --abort                    withdraw it and put the stack back
      -hotfix production                 put it on top of what that stage runs, instead of
                                         on main, and wait for that; trib then merges it
                                         into main too
      -answer "..."                      answer a question that the stage asks about
                                         hotfixes; once for each, in their order
      -no-wait                           don't wait for a stack or a hotfix either
`, landCommand},
	{"prioritize", `  trib prioritize [-ref main] [branch]   put a change before all others in the queue, only
                                         if a person asked for that; without a branch,
                                         it hands over the current one if needed
      -by "Ann"                          who asked for it
      -why "reason"                      show this with it
      -undo                              let it wait its turn again
`, prioritizeCommand},
	{"fix", `  trib fix [-ref main] name              send one available repair to trib-fix-name
      -dry-run                           show what would be sent without claiming it
      -watch                             keep looking for repairs
      -every 1m                          how often to look with -watch
      -limit 2                           most dispatches per branch in 24h
`, fixCommand},
	{"failures", `  trib failures [-ref main] [-json]      show handed-back work and who has it
`, repairCommand},
	{"claim", `  trib claim [-ref main] [-json] branch  take or renew a repair
      -next                              take an available check failure or conflict
                                         instead of naming a branch
      -by name                           identify this person or agent session
      -for 30m                           how long to keep it, at most 24h
`, repairCommand},
	{"release", `  trib release [-ref main] [-json] branch
                                         give up your claim on a repair
      -by name                           the name used to claim it
`, repairCommand},
	{"pause", `  trib pause [-ref main]                 land nothing until trib resume, only if a person
                                         asked for that; work can still be handed over,
                                         checks that run finish, and hotfixes go through
      -new                               take no new work instead, and land what is in
                                         line; add -landing to pause both
      -by "Ann"                          who asked for it
      -why "reason"                      show this to everybody who waits
`, pauseCommand},
	{"resume", `  trib resume [-ref main]                end what trib pause began, only if a person asked
                                         for that; -landing or -new ends just one
      -by "Ann"                          who asked for it
`, pauseCommand},
	{"hotfix", `  trib hotfix [-ref main] stage [branch]
                                         make a branch for a hotfix, off what the stage's
                                         environment runs; without a branch, show the
                                         hotfixes there and whether main has them
`, branchCommand},
	{"run", `  trib run [-ref main] [-stage name]     check the newest commit, skipping what
                                         has evidence, and move the stage's tag
`, verifyCommand},
	{"watch", `  trib watch [-every 10s]                keep doing that as new commits arrive;
                                         takes the same flags as run; without
                                         -stage, it follows every stage
      -managed                           create and reuse a separate watcher repository
                                         for this clone's origin
      -forge-status https://...          say on each pull request where it stands, with a
                                         link to the dashboard at this address
      -land                              also land the work handed over by trib
                                         land, together if they pass together
      -batch 64                          cap requests per landing (0 for no cap)
      -split-concurrency 8               investigate a failed batch in up to eight
                                         parts at once (default 1, requires -land)
      -ahead-min 6                       minimum requests for the next batch
      -ahead                             try the next batch while one is still being
                                         checked, as if that had landed, on workers
                                         that are idle; needs -land and -workers
      -drain 20s                         finish the active landing for up to 20s on shutdown
      -revert                            also take out commits that break a check;
                                         needs -land
      -quarantine                        also keep work landing when a check breaks,
                                         by quarantining what may have broken it;
                                         needs -land
      -page https://...                  also carry out what people promote on that page;
                                         needs its password in TRIB_PASSWORD
      -check-user name                   run the checks as another user, who
                                         can't read your credentials; needs root
      -workers :7338                     run the checks on the workers that connect to that
                                         address, and none here; they need the same
                                         TRIB_WORK_PASSWORD
      -scale 1-4                         start and stop workers as there is work, within
                                         these limits
      -scale-with local                  with this adapter, trib-workers-local
      -clean-every 1h                    how often to check from nothing what has
                                         already passed; 0 for never
`, verifyCommand},
	{"depot", `  trib depot -dir path                   share build outputs on a private network
      -addr 127.0.0.1:7339               listen here
      -size-gib 40                       limit stored outputs to this many GiB
      build -out path -key toolchain     reuse one build output, or build it locally
                                         with the command following --
`, depotCommand},
	{"work", `  trib work -for http://...:7338         run checks for the trib watch at that address, in a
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
`, workCommand},
	{"reconcile", `  trib reconcile [-ref main] [-json] [branch ...]
                                         refresh the queue and show local tips and their
                                         pending ancestors. Defaults to the current branch.
`, reconcileCommand},
	{"tui", `  trib tui                               follow the queue, checks and workers in a terminal
      -demo                              explore sample data without opening a repository
`, tuiCommand},
	{"status", `  trib status [-ref main] [-json]        show each stage's tag, what's missing,
                                         what is being checked, what is waiting and
                                         what is being worked on
`, inspectCommand},
	{"impact", `  trib impact [-ref main] [-graph] [-json] [path ...]
                                         preview first-stage checks, review paths and
                                         overlaps with other work. Name files from the
                                         root or leave them out for the staged tree
      -graph                             compare inputs with dependencies, advice only
      -graph-driver name[,name...]       try these drivers together, implies -graph
`, impactCommand},
	{"conflicts", `  trib conflicts [-ref main] [-json]     preview HEAD against the target and other
                                         branches, showing conflicts and shared files
`, inspectCommand},
	{"cleanup", `  trib cleanup -dry-run [-json]          show which branches trib watch -land would delete
                                         now that they landed, when, and which stay
`, cleanupCommand},
	{"events", `  trib events [-ref main] [-json]        show what happened, oldest first: work, checks,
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
`, inspectCommand},
	{"evidence", `  trib evidence [-ref main] [commit]     show which checks passed on a commit, or else on
                                         HEAD, and where that is written down
      -in-toto                           print an in-toto test result for each pass, for
                                         other tools to sign or to check
      -stats                             explain reuse and reruns in recent landings
      -n 100, -since 2h                  limit -stats by run count or age
      -without 'dir/*.go'                estimate reuse if these files could be left out
                                         of checks, repeat for more patterns
      -json                              print -stats for programs
`, evidenceCommand},
	{"explain", `  trib explain [-ref main] [-json]       show all there is to know about what is
                                         broken or was handed back: the output, the
                                         suspects and how to reproduce it
      -compact                           print a JSON array with up to 2 KiB per break
      -only name                         leave out all that isn't about that branch
                                         or commit
`, inspectCommand},
	{"promote", `  trib promote stage [commit]            show what a stage's environment would get if it ran
                                         that commit, or else the newest one that is ready,
                                         and how far each change was checked
      -from commit                       do it, in place of the commit that runs there now;
                                         also goes back to an older one
      -with version=1.2.0                say what the stage asks for, each with its own -with
      -json                              show it for programs
      -wait 90s, -no-wait                wait at most this long, or not at all
`, promoteCommand},
	{"releases", `  trib releases stage                    show what went to a stage's environment, newest
                                         first: when, who promoted it and each change that
                                         came with it
      -n 10                              how many of the last ones
      -json                              show it for programs, with the files of each change
`, releasesCommand},
	{"times", `  trib times [-ref main]                 show how long recent checks took, how long work
                                         waited to land and what was broken
      -json                              include the watcher build and checks run per landing
`, inspectCommand},
	{"tests", `  trib tests [-ref main]                 show which tests fail at random, got slower or
                                         never run, for checks that say in trib.yaml where
                                         their test reports are
      -retries                           show retry costs, recoveries and related failures
      -json                              show it for programs
      mute NAME -why "reason"            have the failures of a test that fails at random
                                         not count for 7 days; it still runs
      unmute NAME                        have them count again
      -by "Ann"                          who asked for mute or unmute
      -check name                        mute or unmute it only in this check
`, testsCommand},
	{"bottlenecks", `  trib bottlenecks [-ref main]           show where the time goes that work takes to land,
                                         what was handed back and why, and what would make
                                         it land sooner, by going through the last landing
                                         runs again
      -n 100                             how many runs to look at, so that it stays quick
                                         however busy the branch is
      -since 2h                          only runs that began in this time, such as after
                                         a change to the checks
      -if test=30s, -if 'test*=50%'      how long runs would take if checks took that long,
                                         or that part of their time; can be repeated
      -json                              show it for programs
`, bottlenecksCommand},
	{"adapter", `  trib adapter check forge github        run trib-forge-github the way that trib does, and
                                         say which rules for adapters it keeps to; this
                                         only asks, and also goes for stacks, deploy and
                                         workers
      -stage production                  the stage to ask a deploy adapter about, instead
                                         of those that name it in trib.yaml
`, adapterCommand},
	{"hook", `  trib hook risk [branch]                show what the hook that says how risky work is would
                                         hear about a branch, what it answers, and what trib
                                         would do then; it runs here and changes nothing
      -use name                          the hook to ask, instead of the one in trib.yaml;
                                         or the path of a program, such as ./my-rules
      -queued agent                      as if an agent, or a person, had queued it
      -approved ann,kim                  as if they had approved its pull requests
      -json                              show it for programs
`, hookCommand},
	{"serve", `  trib serve [-addr 127.0.0.1:7337]      show the same on a web page; to let other
                                         machines in, set TRIB_PASSWORD
      -people name                       let people sign in with their own account, with
                                         the adapter trib-people-<name>
`, inspectCommand},
	{"host", `  trib host [-addr 127.0.0.1:7337]       look after several projects, with one page for
                                         all; each has its own trib watch, and workers
                                         run the checks
      -dir trib-host                     where to keep its settings and clones
      -connect name                      let people connect accounts on the page, with the
                                         adapter trib-connect-<name>; with -watch, let that
                                         log in to the projects whose addresses are https://
      -workers :7338                     also listen for workers for all projects here
                                         with TRIB_WORK_PASSWORD, on a private network
      -pages                             only show the projects in TRIB_PROJECTS, each
                                         with a trib watch that runs elsewhere
      -people name                       with -pages, let people sign in and see the
                                         projects that they have access to
      -watch                             only run a trib watch for each of the projects in
                                         TRIB_PROJECTS; -addr is where workers connect, and
                                         each one takes work from all projects
      -page http://...                   with -watch, the page of trib host -pages
      -forge-status https://...          with -watch, as for trib watch, with that page's
                                         address in public; needs -land after the --
      -share TRIB_ADAPTER_...            share only adapter variables with this prefix
      -deploys url                       give the rest to the watcher for this exact https://
                                         repository address. With -watch use a project name
      -scale 1-4 -scale-with name        with -workers or -watch, scale across all projects
      -- -land ...                       with -watch, flags for each trib watch
`, hostCommand},
	{"profile", `  trib profile cpu|heap|trace|goroutines [-of watch]
                                         look into the trib watch that runs in this clone, or
                                         with -of the trib work or serve; for go tool pprof,
                                         or go tool trace for a trace; goroutines are text
      -for 10s                           how long to look, for cpu and trace
`, profileCommand},
	{"guard", `  trib guard [on|off]                    say whether this clone's git hooks keep work from
                                         going around trib, or turn them on or off: one
                                         refuses a push to main, and one says which checks
                                         a commit has no pass for
      -ref main                          the branch that work lands on; flags go first
      -commit-only                       change just the pre-commit hook, leaving pushes alone
      -checks                            check staged files in pre-commit instead of warning
      -share                             check and share local passes in commit messages
      -only fmt,lint                     check just these names in pre-commit
      -run script/trib                   what the hooks run, if not the trib on the PATH
`, guardCommand},
	{"agent", `  trib agent install                     install the skill for this user in existing
                                         ~/.claude and ~/.codex directories
      --format claude,codex              choose one or both, even on a new machine.
                                         Repeat the flag or separate names with commas.
      --force                            replace a skill whose contents differ
`, agentCommand},
	{"skill", `  trib skill                             print a skill for coding agents, as SKILL.md
`, skillCommand},
	{"version", `  trib version                           say which release this is, or which commit
`, versionCommand},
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

func skillCommand(_ context.Context, flags *flag.FlagSet, args []string) error {
	if err := parse(flags, args); err != nil {
		return err
	}
	fmt.Print(skills.Trib)
	return nil
}
