package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// recheckAfter is how long trib leaves a check alone that failed in an
// environment. Unlike files, an environment can recover without a new commit.
const recheckAfter = 5 * time.Minute

// maxRecheck is how long that gets for other stages, where it doubles each time.
const maxRecheck = time.Hour

var environmentClient = &http.Client{Timeout: 10 * time.Second}

var commitID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// runningAt asks a stage's environment at its address which commit it runs.
func runningAt(ctx context.Context, stage Stage) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stage.Environment, nil)
	if err != nil {
		return "", err
	}
	res, err := environmentClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("asking what %s is running: %w", stage.Name, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("asking what %s is running: %s answered %s", stage.Name, stage.Environment, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 128))
	if err != nil {
		return "", fmt.Errorf("asking what %s is running: %w", stage.Name, err)
	}
	commit := strings.TrimSpace(string(body))
	if !commitID.MatchString(commit) {
		return "", fmt.Errorf("asking what %s is running: %s didn't answer with a full commit hash", stage.Name, stage.Environment)
	}
	return commit, nil
}

// onStageLine also admits a stage's hotfixes before they reach the branch.
func (r Repo) onStageLine(head, stage, commit string) (bool, error) {
	if on, err := r.onMainline(head, commit); err != nil || on {
		return on, err
	}
	tip, err := r.ref(r.at(hotfixBranch(stage)))
	if err != nil || tip == "" {
		return false, err
	}
	return r.onMainline(tip, commit)
}

// observe moves an environment's tag to the commit that it says it runs. The tag
// can move back, because an environment can.
func (t *Trib) observe(ctx context.Context, ref string, stage Stage, shared bool) error {
	commit, err := t.running(ctx, ref, stage, time.Now().Add(-askEvery))
	if err != nil {
		return err
	}
	head, err := t.repo.commit(ref)
	if err != nil {
		return err
	}
	known, err := t.repo.onStageLine(head, stage.Name, commit)
	if err != nil || !known {
		return fmt.Errorf("%s is running %s, which isn't on %s", stage.Name, short(commit), strings.TrimPrefix(strings.TrimPrefix(ref, "refs/remotes/"), "refs/heads/"))
	}
	return t.nowRuns(ctx, stage, commit, shared)
}

// nowRuns moves an environment's tag to a commit that was seen running there.
func (t *Trib) nowRuns(ctx context.Context, stage Stage, commit string, shared bool) error {
	defer t.repo.lockRefs()()
	tag := stage.EnvironmentTag()
	raw, was, err := t.repo.tag(tag)
	if err != nil || was == commit {
		return err
	}
	if shared {
		if err := t.repo.pushTag(ctx, tag, commit, raw); err != nil {
			return err
		}
	}
	if err := t.repo.moveTag(tag, commit, raw); err != nil {
		return err
	}
	fmt.Fprintf(t.out, "%s is now running %s\n", stage.Name, short(commit))
	return nil
}

// Only a ready target may advance the stage. Early checks can gather
// evidence, while a waiting stage has no commit to check.
type stageTarget interface {
	planFor(*Trib, *Config, Stage) (*plan, error)
}
type readyCommit string
type waitingStage string
type earlyCommit struct {
	running string
	before  string
}

func (c readyCommit) planFor(t *Trib, config *Config, stage Stage) (*plan, error) {
	return t.planCommit(string(c), config, stage)
}

func (w waitingStage) planFor(t *Trib, _ *Config, stage Stage) (*plan, error) {
	p := &plan{waiting: string(w), stage: stage}
	var err error
	p.tagRaw, p.tagged, err = t.repo.tag(stage.Tag())
	return p, err
}

// reached chooses the newest commit a stage may check.
func (t *Trib) reached(config *Config, stage Stage, head string) (stageTarget, error) {
	before, ok := config.Before(stage)
	if !ok {
		return readyCommit(head), nil
	}
	passes, err := t.repo.stagePasses(before)
	if err != nil {
		return nil, err
	}
	if stage.Environment == "" {
		if passes.latest == "" {
			return waitingStage("nothing has passed " + before.Name + " yet"), nil
		}
		if why, err := t.repo.confidenceConflict(head, before.Tag(), passes.latest); err != nil || why != "" {
			return waitingStage(why), err
		}
		return readyCommit(passes.latest), nil
	}
	_, running, err := t.repo.tag(stage.EnvironmentTag())
	if err != nil {
		return nil, err
	}
	if running == "" {
		return waitingStage("nobody has asked it what it is running yet"), nil
	}
	// An environment can expose the new commit before deployment finishes,
	// for example while a release workflow is still updating its packages.
	if stage.Deploys() {
		rep, err := t.repo.promotions(stage.Name)
		if err != nil {
			return nil, err
		}
		if active := rep.active(); active != nil && active.Commit == running {
			return waitingStage("still deploying " + short(running)), nil
		}
	}
	return t.eligible(config, stage, head, passes, running)
}

// eligible is shared by new checks and recorded early passes.
func (t *Trib) eligible(config *Config, stage Stage, head string, passes stagePasses, ran string) (stageTarget, error) {
	// Early passes and environment tags can outlive a branch rewrite too.
	if on, err := t.repo.onStageLine(head, stage.Name, ran); err != nil || !on {
		return waitingStage(fmt.Sprintf("%s is outside the watched branch and its hotfixes", short(ran))), err
	}
	// Never extend a pass through ignored files on another branch.
	if passes.latest != "" && passes.latest != ran {
		if ok, err := t.repo.onMainline(head, passes.latest); err != nil {
			return nil, err
		} else if !ok {
			passes.latest = ""
		}
	}
	target, err := t.passedBefore(config, passes, ran)
	if err != nil {
		return nil, err
	}
	if _, ready := target.(readyCommit); !ready {
		// Hotfixes may reach this environment ahead of the previous stage.
		fix, err := t.runsHotfix(head, stage.Name, ran)
		if err != nil {
			return nil, err
		}
		if fix {
			return readyCommit(ran), nil
		}
	}
	return target, nil
}

// A stage may catch up with a running commit, but it won't go back to
// verify one it already skipped.
func (t *Trib) passedBefore(config *Config, passes stagePasses, ran string) (stageTarget, error) {
	early := earlyCommit{ran, passes.stage}
	if passes.latest == "" {
		return early, nil
	}
	ok, err := t.repo.contains(passes.latest, ran)
	if err != nil {
		return nil, err
	}
	if !ok {
		return early, nil
	}
	same, err := t.sameAs(config, ran, passes.latest)
	if err != nil {
		return nil, err
	}
	// An equivalent ignored-files target must itself have been verified.
	for _, c := range []string{same, ran} {
		if passes.verified(c) {
			return readyCommit(c), nil
		}
	}
	return waitingStage(fmt.Sprintf("it is running %s, which has no recorded pass for %s", short(ran), passes.stage)), nil
}

// sameAs returns the newest commit, up to another one, that would be the same in an
// environment as the one running there, because all since then only changed ignored files.
func (t *Trib) sameAs(config *Config, running, upTo string) (string, error) {
	if len(config.Ignore) == 0 || running == upTo {
		return running, nil
	}
	args := []string{"rev-list", "--first-parent", "--reverse", running + ".." + upTo, "--"}
	out, err := t.repo.git(append(args, pathspecs(config.Needed())...)...)
	if err != nil {
		return "", err
	}
	same := upTo
	if first, _, _ := strings.Cut(out, "\n"); first != "" {
		if same, err = t.repo.commit(first + "^1"); err != nil {
			return "", err
		}
	}
	// What runs there may come from a branch, and then the line doesn't lead through it.
	if after, err := t.repo.contains(same, running); err != nil || !after {
		return running, err
	}
	return same, nil
}

// passedThere marks the checks that passed in an environment on an earlier commit that is
// the same there, so a commit that only changes ignored files needs none of them again.
func (t *Trib) passedThere(p *plan) error {
	if p.tagged == "" || p.running == p.target || p.pending == 0 {
		return nil
	}
	if since, err := t.repo.contains(p.tagged, p.running); err != nil || !since {
		return err
	}
	then, err := t.repo.config(p.tagged)
	if err != nil {
		return nil // it can't say what passed there
	}
	stage, err := then.Stage(p.stage.Name)
	if err != nil {
		return nil
	}
	for i, c := range p.checks {
		if slices.Contains(stage.Checks, c.name) && then.Used(stage, c.name).Command() == c.Command() {
			p.checks[i].evidence = p.tagged
		}
	}
	return nil
}

// follower keeps verifying one of the later stages while Watch gets on with the
// first. Those stages are the slow ones, and mustn't hold up landing.
type follower struct {
	*Trib
	stage string
	stop  func()
	idle  chan struct{} // holds a token unless a round is under way
	next  time.Time     // this and the rest are only touched by whoever holds the token
	began time.Time     // when the last round did
	wait  time.Duration
}

// followers are the later stages a Watch is following.
type followers struct {
	mu sync.Mutex
	by map[string]*follower // by name
}

// all returns them as they are now, because landing goes on while more can come.
func (fs *followers) all() []*follower {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return slices.Collect(maps.Values(fs.by))
}

// meanwhile keeps starting rounds until stop is called, while Watch is busy with work to
// land or with the first stage. That can take minutes, and an environment that changes in
// the meantime shouldn't wait for it.
func (fs *followers) meanwhile(ctx context.Context, t *Trib, branch, ref string, shared bool, every time.Duration) (stop func()) {
	busy, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-busy.Done():
				return
			case <-time.After(every):
			}
			// If this fails, it does again once Watch gets to it, which then says so.
			fs.tick(ctx, t, branch, ref, shared, every)
		}
	}()
	return func() { cancel(); <-done }
}

// tick starts a round for each later stage that isn't already busy with one.
func (fs *followers) tick(ctx context.Context, t *Trib, branch, ref string, shared bool, every time.Duration) error {
	head, err := t.repo.commit(ref)
	if err != nil {
		return err
	}
	config, err := t.repo.config(head)
	if err != nil {
		return err
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, stage := range config.Stages[1:] {
		f := fs.by[stage.Name]
		if f == nil {
			backend := behindOf(t.backend)
			if stage.Environment != "" {
				backend = apart(t.backend) // it looks at something that runs elsewhere
			}
			f = &follower{Trib: t.watchTask(backend), stage: stage.Name, idle: make(chan struct{}, 1), wait: every}
			f.reverts = t.reverts
			f.clean, f.schedule.interval = t.clean, t.schedule.interval
			f.stop = f.startReporting(ctx)
			f.idle <- struct{}{}
			fs.by[stage.Name] = f
		}
		select {
		case <-f.idle:
		default:
			continue
		}
		if time.Now().Before(f.next) && !f.changedSince(stage, f.began) {
			f.idle <- struct{}{}
			continue
		}
		f.began = time.Now()
		go func() {
			defer func() { f.idle <- struct{}{} }()
			p, err := f.step(ctx, branch, ref, f.stage, shared)
			if ctx.Err() == nil {
				f.wait = verificationWait(every, f.wait, err)
				f.reportOutcome(p, err, f.wait)
				if err != nil {
					f.next = time.Now().Add(f.wait)
				}
			}
		}()
	}
	return nil
}

// changedSince says whether a promotion got to an environment since then. One that couldn't
// say what it runs may well be able to now.
func (t *Trib) changedSince(stage Stage, since time.Time) bool {
	if !stage.Deploys() {
		return false
	}
	rep, err := t.repo.promotions(stage.Name)
	last := rep.lastDeployment()
	return err == nil && last != nil && last.State == PromotionStateDone && last.Ended.After(since)
}

// close waits for every round to end, once the context they run in is cancelled.
func (fs *followers) close() {
	for _, f := range fs.all() {
		<-f.idle
		f.searches.wg.Wait()
		f.stop()
	}
}

var errMoved = errors.New("the environment changed")

// stillRunning makes sure that checks were about the commit they were meant for.
func (t *Trib) stillRunning(ctx context.Context, ref string, stage Stage, commit string) error {
	now, err := t.running(ctx, ref, stage, time.Now())
	if err == nil && now != commit {
		return errMoved
	}
	return err
}
