package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	cfg "github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/git"
)

// mergeHead returns the other commit of an in-progress merge. The file
// belongs to this worktree. Let Git verify it whenever it might exist.
func (r Repo) mergeHead() string {
	if dirs, ok := r.gitDirs(); ok {
		if _, err := os.Lstat(filepath.Join(dirs.Worktree, "MERGE_HEAD")); os.IsNotExist(err) {
			return ""
		}
	}
	head, err := r.run(git.Revision("MERGE_HEAD").VerifyCommit()...)
	if err != nil {
		return ""
	}
	return head
}

// CommitOptions selects the stage and any hotfix exceptions for one commit.
type CommitOptions struct {
	Shadow bool   // measure predicted landing inputs alongside conflict warnings
	Title  string // what to announce the work as, if the project wants that and nobody did
	Stage  string
	Skip   string
	Why    string
	Only   []string // these checks and no others
	Try    bool     // nothing is going to be committed, so there may be nothing staged
	// Target is the branch that the work is for. CommitInSteps stops if it conflicts
	// with that, and warns about other work on its way there, unless this is empty.
	Target string
}

// staged is what is about to be committed, and the stage it has to pass.
type staged struct {
	tree, head string
	preview    string // final tree calculated during conflict warnings
	predict    string // one check enabled in this clone
	config     *Config
	private    string // contents of the clone's config, outside the staged tree
	stage      Stage
	skip       []string
	why        string
	target     string // the branch that it is for, if known
}

// Only staged checks can fall back to a private draft. A broken project
// file is an error, and the watcher always reads the committed file.
func (r Repo) stagedConfig(tree string) (*Config, string, error) {
	project, err := r.config(tree)
	if !errors.Is(err, errNoConfig) {
		return project, "", err
	}
	path, pathErr := r.ownFile(cfg.File)
	if pathErr != nil {
		return nil, "", pathErr
	}
	data, readErr := os.ReadFile(path)
	if os.IsNotExist(readErr) {
		return nil, "", fmt.Errorf("%w, or try trib init -local for private checks", err)
	}
	if readErr != nil {
		return nil, "", readErr
	}
	private, parseErr := cfg.Parse(data)
	if parseErr != nil {
		return nil, "", fmt.Errorf("%s: %w", path, parseErr)
	}
	return private, string(data), nil
}

func (t *Trib) staging(opts CommitOptions) (*staged, error) {
	skip := words([]string{opts.Skip})
	why := strings.Join(strings.Fields(opts.Why), " ")
	if len(skip) > 0 && why == "" {
		return nil, errors.New("skipping a check needs a reason, with -why")
	}

	tree, err := t.repo.commands().WriteTree(context.Background())
	if err != nil {
		return nil, err
	}
	head, err := t.repo.commit("HEAD")
	if err != nil {
		return nil, err
	}
	if headTree, err := t.repo.tree(head); err != nil {
		return nil, err
	} else if headTree == tree {
		// A merge is worth committing even if it leaves the files as they were.
		if t.repo.mergeHead() == "" && !opts.Try {
			return nil, errors.New("nothing staged to commit")
		}
	}
	config, private, err := t.repo.stagedConfig(tree)
	if err != nil {
		return nil, err
	}
	stage, err := config.Stage(opts.Stage)
	if err != nil {
		return nil, err
	}
	if stage.Environment != "" {
		return nil, fmt.Errorf("%s checks what is running, so it can't check staged files", stage.Name)
	}
	for _, c := range skip {
		if _, ok := config.Checks[c]; !ok {
			return nil, fmt.Errorf("there is no check called %q in %s to skip", c, cfg.File)
		}
	}
	for _, c := range opts.Only {
		if !slices.Contains(stage.Checks, c) {
			return nil, fmt.Errorf("%s has no check called %q, only %s", stage.Name, c, strings.Join(stage.Checks, ", "))
		}
	}
	stage.Checks = slices.DeleteFunc(slices.Clone(stage.Checks), func(c string) bool {
		return slices.Contains(skip, c) || len(opts.Only) > 0 && !slices.Contains(opts.Only, c)
	})
	if private != "" {
		opts.Target = ""
	}
	for _, name := range stage.Checks {
		if worker := config.Checks[name].RunsOn; worker != "" {
			if private != "" {
				return nil, fmt.Errorf("%s needs a worker, so it can't run as a private check", name)
			}
			if len(opts.Only) > 0 {
				return nil, fmt.Errorf("%s runs on %s at landing", name, worker)
			}
		}
	}
	return &staged{tree: tree, head: head, config: config, private: private, stage: stage, skip: skip, why: why, target: opts.Target}, nil
}

// Commit runs a stage's checks against the staged files and, if they pass,
// commits them with the evidence as trailers. The checks see exactly what will
// be committed, so unstaged edits and stray files can't make them pass.
func (t *Trib) Commit(ctx context.Context, opts CommitOptions, gitArgs []string) error {
	s, err := t.staging(opts)
	if err != nil {
		return err
	}
	trailers, err := t.checkStaged(ctx, s, t.out, nil)
	if err != nil {
		return err
	}
	return t.commitStaged(s, trailers, gitArgs)
}

// Check runs a stage's checks, or only some, against the staged files as Commit would, but
// commits nothing. Commit doesn't run again what passed here. What fails isn't made sure of,
// so that whoever is still working on it hears of it at once.
func (t *Trib) Check(ctx context.Context, opts CommitOptions) error {
	opts.Try = true
	s, err := t.staging(opts)
	if err != nil {
		return err
	}
	if changed, err := t.repo.git("diff", "--name-only"); err != nil {
		return err
	} else if changed != "" {
		fmt.Fprintln(t.out, "note: changes that aren't staged aren't checked")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	failed := "" // written under the lock of the checks, and read once they are done
	_, err = t.checkStaged(ctx, s, t.out, func(check string, _ bool) {
		if failed == "" {
			failed = check
		}
		cancel()
	})
	switch {
	case failed != "":
		fmt.Fprintf(t.out, "%s failed, so the others were stopped. Mend it, stage that, and run this again. If your change can't be why, trib commit makes sure\n", failed)
		return ErrChecksFailed
	case err != nil:
		return err
	}
	fmt.Fprintln(t.out, "nothing was committed. Whatever passed doesn't run again in trib commit, unless files that it sees change")
	return nil
}

// checkStaged runs the checks, and returns the evidence.
func (engine *Trib) checkStaged(ctx context.Context, s *staged, out io.Writer, onFailure func(string, bool)) ([]string, error) {
	// The index snapshot shares the repository and backend with its caller.
	// Its reporter, output and remembered passes live only for this attempt.
	t := newTrib(engine.repo, engine.backend, out)
	t.limits = limits{} // this machine may be slower than the one that the usual times are from
	t.clean = engine.clean
	t.mutes.of(cmp.Or(s.target, "main"))
	// Backends run commits, so wrap the staged files in one no branch points to.
	candidate, err := t.repo.git("-c", "commit.gpgSign=false", "commit-tree", s.tree, "-p", s.head, "-m", "trib: staged files")
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(t.out, "%s: checking staged files\n", s.stage.Name)
	if len(s.config.Skipped) > 0 {
		fmt.Fprintln(t.out, saySkipped("this version of trib", s.config.Skipped))
	}
	stage := s.stage
	stage.Checks = slices.DeleteFunc(slices.Clone(stage.Checks), func(name string) bool {
		if worker := s.config.Checks[name].RunsOn; worker != "" {
			fmt.Fprintf(out, "  defer %s runs on %s at landing\n", name, worker)
			return true
		}
		return false
	})
	if usesMise(s.config, stage) {
		folders := s.config.MiseFolders()
		tools, batchErr := t.repo.commands().TreeFiles(ctx, s.tree, cfg.ToolFiles(folders))
		files := func(name string) string {
			if batchErr == nil {
				return tools[name]
			}
			data, _ := t.repo.git("cat-file", "blob", s.tree+":"+name)
			return data
		}
		if warning := cfg.LooseTools(files, folders); warning != "" {
			fmt.Fprintln(t.out, warning)
		}
	}
	// Nothing is reported from here, but the last report that was fetched says which
	// checks have to run from nothing.
	t.live = &reporter{wake: make(chan struct{}, 1)}
	t.live.open(t.repo, stage.Name, false)
	// Checks whose files haven't changed since they last passed have nothing to add.
	var found passes
	var timings []Timing
	if s.private == "" {
		found, timings, err = t.evidenceBeyond(s.head, cmp.Or(s.target, "main"))
		if err != nil {
			return nil, err
		}
	}
	checks, err := t.planChecks(s.config, stage, candidate, found)
	if err != nil {
		return nil, err
	}
	// An earlier try may have got some of the way with the same files.
	if !t.clean {
		if t.history, err = t.repo.remembered(); err != nil {
			return nil, err
		}
	}
	run := checkRun{Trib: t, persist: true, onFailure: onFailure, base: s.head}
	if s.private != "" {
		run.private = s.config
	}
	var trial predictedCheck
	if s.predict != "" {
		trial.watch(ctx, &run, s, found, timings)
	}
	trailers, err := run.execute(ctx, candidate, checks, nil)
	trailers = trial.finish(t.out, trailers, err)
	if ctx.Err() != nil {
		return nil, errors.New("stopped before every check had an answer, so nothing was committed; run it again to go on with the rest")
	}
	if f, ok := errors.AsType[*failure](err); ok {
		t.excuse(s, f)
	} else if u := untold(err); u != nil && s.private == "" {
		return nil, fmt.Errorf("%w\nnothing was committed, and nothing says that your change is wrong. Run the same command again once that is over, or commit with git commit, and trib land has the checks run elsewhere", u)
	}
	return trailers, err
}

func usesMise(config *Config, stage Stage) bool {
	return slices.ContainsFunc(stage.Checks, func(name string) bool { return len(config.Checks[name].Mise) > 0 })
}

// commitStaged commits the staged files, if they are still what was checked.
func (t *Trib) commitStaged(s *staged, trailers, gitArgs []string) error {
	if now, err := t.repo.commands().WriteTree(context.Background()); err != nil {
		return err
	} else if now != s.tree {
		return errors.New("staged files changed while the checks ran, so nothing was committed")
	}
	args := append([]string{"commit"}, gitArgs...)
	if s.private != "" {
		_, current, err := t.repo.stagedConfig(s.tree)
		if err != nil {
			return err
		}
		if current != s.private {
			return errors.New("private checks changed while they ran, so nothing was committed. Run trib commit again")
		}
		return t.gitCommit(s.tree, args)
	}
	if len(s.skip) > 0 {
		args = append(args, "--trailer", skipTrailer+": "+strings.Join(s.skip, ", "), "--trailer", reasonTrailer+": "+s.why)
	}
	if branch, err := t.repo.commands().CurrentBranch(context.Background()); err == nil {
		if stage := t.repo.hotfixFor(context.Background(), branch); stage != "" {
			args = append(args, "--trailer", hotfixForTrailer+": "+stage)
		}
	}
	for _, tr := range append(slices.Clone(trailers), t.by.trailers()...) {
		if tr != "" {
			args = append(args, "--trailer", tr)
		}
	}
	return t.gitCommit(s.tree, args)
}

func (t *Trib) gitCommit(tree string, args []string) error {
	// The guard can skip its own checks without suppressing other Git hooks.
	summary, err := t.repo.commands().RunEnv(context.Background(), []string{"TRIB_COMMIT_TREE=" + tree}, "", args...)
	if err != nil {
		return err
	}
	fmt.Fprintln(t.out, summary)
	return nil
}
