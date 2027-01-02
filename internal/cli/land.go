package cli

import (
	"context"
	"errors"
	"flag"
	"os"

	"github.com/getstackit/trib/internal/engine"
)

var landCmd = command{
	name: "land", run: landCommand,
	help: `  trib land [-ref main] [-m title]       hand over the current branch to be merged
                                         into main, and say where it is in line; go on
                                         with other work meanwhile, and the next trib
                                         command says if it was handed back
      -wait 90s                          wait this long for it to land; exit status 3
                                         means that it is still queued
      -scope name                        record the task on this request and landing
      -after branch                      wait for this published tip to land first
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
`,
}

func landCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	var resume int
	flags.IntVar(&resume, "resume", 0, "")
	var stack, preview, abort bool
	var title, hotfix, heal string
	var scope, after string
	flags.StringVar(&scope, "scope", "", "")
	flags.StringVar(&after, "after", "", "")
	var again, below bool
	var answers messages
	wait := waitFlags(flags)
	flags.StringVar(&heal, "heal", "", "")
	flags.BoolVar(&stack, "stack", false, "")
	flags.BoolVar(&preview, "dry-run", false, "")
	flags.BoolVar(&abort, "abort", false, "")
	repo := targetFlags(flags)
	flags.StringVar(&hotfix, "hotfix", "", "")
	flags.StringVar(&title, "m", "", "")
	flags.Var(&answers, "answer", "")
	flags.BoolVar(&again, "again", false, "")
	flags.BoolVar(&below, "with-below", false, "")
	if err := parse(flags, args); err != nil {
		return err
	}
	if err := checkNames(flags); err != nil {
		return err
	}
	resumeSet, healSet := false, false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "heal" {
			healSet = true
		}
		if f.Name == "resume" {
			resumeSet = true
		}
	})
	if (scope != "" || after != "") && (stack || hotfix != "" || healSet) {
		return errors.New("use -scope and -after with ordinary branch submissions")
	}
	if healSet && (heal == "" || stack || again || below || abort || hotfix != "" || title != "" || resumeSet || wait.Timeout != 0) {
		return errors.New("use land -heal TOP with only -ref, -dry-run or -no-wait")
	}
	if resumeSet && (!stack || resume <= 0 || preview || abort || wait.NoWait || title != "") {
		return errors.New("use land --stack --resume PR with a positive PR number and optionally -ref or -wait")
	}
	if stack && hotfix != "" {
		return errors.New("choose either --stack or --hotfix")
	}
	if len(answers) > 0 && hotfix == "" {
		return errors.New("-answer is for a hotfix, with -hotfix and its stage")
	}
	if (preview || abort) && !stack && !healSet || preview && abort {
		return errors.New("use --dry-run or --abort with land --stack")
	}
	if err := validateWait(wait); err != nil {
		return err
	}
	if again && (stack || hotfix != "") {
		return errors.New("-again is for a branch by itself; a stack or a hotfix has another go when you run the same command")
	}
	if below && (stack || hotfix != "") {
		return errors.New("-with-below is for a branch by itself; --stack lands all of a stack, and a hotfix takes what is below it")
	}
	t, err := repo.open()
	if err != nil {
		return err
	}
	t.NewsFrom(os.Getenv(engine.PageVariable), os.Getenv(engine.NewsTokenVariable))
	if healSet {
		return t.HealStack(ctx, repo.ref, heal, preview)
	}
	if resumeSet {
		return t.ResumeStack(ctx, repo.ref, resume, *wait)
	}
	if stack {
		action := engine.StackSubmit
		switch {
		case preview:
			action = engine.StackPreview
		case abort:
			action = engine.StackAbort
		}
		return t.LandStack(ctx, repo.ref, title, action, *wait)
	}
	if hotfix != "" { // it goes on top of what that stage runs, and trib brings it to ref later
		return t.LandHotfix(ctx, repo.ref, hotfix, engine.HotfixOptions{Title: title, Answers: answers, Wait: *wait})
	}
	// Landing goes on by itself. A stack and a hotfix have more to do here once they landed.
	wait.NoWait = wait.Timeout == 0
	if scope == "" {
		scope = os.Getenv("TRIB_SCOPE")
	}
	return t.Land(ctx, repo.ref, engine.LandOptions{Title: title, Scope: scope, After: after, Again: again, Below: below, Wait: *wait})
}
