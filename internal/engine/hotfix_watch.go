package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/held"
	"github.com/getstackit/trib/internal/protocol"
)

// hotfixer lands hotfixes and looks after them, apart from the rest of Watch. They can't
// wait for what else is being checked.
type hotfixer struct {
	*Trib
	branch string // the main one
	every  time.Duration
	by     map[string]*stageHotfixes // by stage
	moved  bool                      // it has pushed something since the last fetch
	// unhurried runs what hotfixes landed without. It gives way to landing.
	unhurried Backend
}

// stageHotfixes tracks one environment and its background checks.
type stageHotfixes struct {
	*lander
	unhurried Backend
	mu        sync.Mutex // guards what follows
	kept      hotfixReport
	busy      bool // whether those checks are running
	wg        sync.WaitGroup
}

// startHotfixing does that until ctx is cancelled. The returned function waits for the end.
func (t *Trib) startHotfixing(ctx context.Context, branch string, every time.Duration) (wait func()) {
	h := &hotfixer{Trib: t.watchTask(inHurry(t.backend)), branch: branch, every: every, by: map[string]*stageHotfixes{}, unhurried: behindOf(t.backend)}
	poll := pollLoop{stagger: every / 3, every: every, problem: "trouble with hotfixes"}
	waitForPoll := poll.start(ctx, h.out, func(bool) (bool, error) { return h.round(ctx) })
	return func() {
		waitForPoll()
		for _, s := range h.by {
			s.wg.Wait()
		}
	}
}

func (h *hotfixer) round(ctx context.Context) (busy bool, err error) {
	ref := h.repo.at(h.branch)
	config, err := h.repo.config(ref)
	if err != nil {
		return false, err
	}
	if !slices.ContainsFunc(config.Stages, func(s Stage) bool { return s.Environment != "" }) {
		return false, nil
	}
	// The rest of Watch fetches too, unless it is busy with something.
	if h.moved || !h.page.recentFetch(h.repo, h.every) {
		if err := h.repo.fetch(ctx, h.branch); err != nil {
			return false, err
		}
		h.moved = false
	}
	var errs []error
	for _, stage := range config.Stages[1:] {
		if stage.Environment == "" {
			continue
		}
		more, err := h.tend(ctx, config, ref, stage)
		if err != nil && ctx.Err() == nil {
			errs = append(errs, fmt.Errorf("%s: %w", stage.Name, err))
		}
		busy = busy || more
	}
	h.moved = h.moved || busy
	return busy, errors.Join(errs...)
}

// stage restores the last published reports once per environment.
func (h *hotfixer) stage(ctx context.Context, ref, name, firstStage string) (*stageHotfixes, error) {
	if s := h.by[name]; s != nil {
		return s, nil
	}
	branch := hotfixBranch(name)
	s := &stageHotfixes{lander: &lander{
		Trib:   h.watchTask(h.backend),
		branch: branch, hotfix: name, main: ref, every: h.every,
	}, unhurried: h.unhurried}
	s.live = &reporter{wake: make(chan struct{}, 1)}
	s.live.open(h.repo, firstStage, false)
	if err := s.restoreQueue(ctx); err != nil {
		return nil, err
	}
	if err := h.events.readClaimed(h.repo, protocol.Hotfixes+name, &s.kept); err != nil {
		return nil, err
	}
	h.by[name] = s

	return s, nil
}

// tend moves the hotfixes of a stage along by one step.
func (h *hotfixer) tend(ctx context.Context, config *Config, ref string, stage Stage) (busy bool, err error) {
	branch := hotfixBranch(stage.Name)
	tip, err := h.repo.ref(h.repo.at(branch))
	if err != nil {
		return false, err
	}
	asked, err := h.repo.markers(branch)
	if err != nil || tip == "" && len(asked) == 0 {
		return false, err
	}
	_, running, err := h.repo.tag(stage.EnvironmentTag())
	if err != nil {
		return false, err
	}
	if running == "" {
		return false, fmt.Errorf("it isn't known what it runs, so nothing can go on top of that")
	}
	s, err := h.stage(ctx, ref, stage.Name, config.Stages[0].Name)
	if err != nil {
		return false, err
	}
	if gone, err := s.track(ctx, ref, tip, running); err != nil {
		return false, err
	} else if gone {
		return true, nil
	}
	if tip != "" {
		if err := s.makeUp(ctx, ref, tip); err != nil {
			return false, err
		}
	}
	if len(asked) == 0 {
		return false, nil
	}
	// Whatever is being deployed now is what the next one has to go on top of.
	if _, busy, err := h.promoting(stage.Name); err != nil || busy {
		return false, err
	}
	// Landing one says so in the promotions, which a newer watcher may speak for by now.
	if h.events.takenOver(promotionPart(stage.Name)) {
		return false, nil
	}
	head := tip
	if head == "" {
		head = running
	}
	busy, err = s.landNext(ctx, config, ref, head)
	s.report.ActiveBatch, s.report.Error = nil, ""
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
	} else if err != nil {
		s.report.Error = err.Error()
	}
	return busy, errors.Join(err, s.publish(ctx))
}

// Hotfixes wait for the active deployment even when a newer request was
// refused. A fresh request also gets a chance to be accepted first.
func (t *Trib) promoting(stage string) (rep PromotionReport, busy bool, err error) {
	id, asked, err := t.asked(stage)
	if err != nil {
		return rep, false, err
	}
	if rep, err = t.repo.promotions(stage); err != nil {
		return rep, false, err
	}
	pending := id != "" && rep.answer(id).ID == "" && time.Since(asked.Time) < AskFresh
	return rep, rep.active() != nil || pending, nil
}

// advancesHotfix keeps the branch when deployment moves forward along
// its first-parent history. A release from another line or a rollback
// to one retires the branch. The caller filters out unchanged deployments.
func advancesHotfix(newestFirst []string, base, previous, running string) bool {
	line := append(slices.Clone(newestFirst), base)
	current, prior := slices.Index(line, running), slices.Index(line, previous)
	return current >= 0 && (prior < 0 || current <= prior)
}

// track ends the hotfix branch once the environment has moved on from it, to something that
// came another way or back to what it ran before. If it went back to an earlier hotfix, the
// branch goes back to that, which main still needs. It reports whether it did either.
func (s *stageHotfixes) track(ctx context.Context, ref, tip, running string) (gone bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.kept.Running
	if was == running {
		return false, nil
	}
	next := hotfixReport{Running: running, Runs: s.kept.Runs}
	if tip == "" {
		return false, s.keep(ctx, next, nil)
	}
	base, own, err := s.repo.offLine(tip, ref)
	if err != nil {
		return false, err
	}
	if advancesHotfix(own, base, was, running) {
		return false, s.keep(ctx, next, nil)
	}
	name := git.Branch(s.branch)
	if slices.Contains(own, running) {
		if err := s.keep(ctx, next, git.Transaction{git.Update(name, tip, running)}); err != nil {
			return false, err
		}
		fmt.Fprintf(s.out, "%s went back to %s, and so does its hotfix branch\n", s.hotfix, short(running))
		return true, nil
	}
	next.Runs = nil
	with := git.Transaction{git.Delete(name, tip)}
	if err := s.keep(ctx, next, with); err != nil {
		return false, err
	}
	fmt.Fprintf(s.out, "%s runs %s now, so its hotfix branch is gone\n", s.hotfix, short(running))
	return true, nil
}

// keep shares a new report.
func (s *stageHotfixes) keep(ctx context.Context, rep hotfixReport, with git.Transaction) error {
	held.Must(&s.mu)
	data, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	events := changing(nil, strings.TrimPrefix(protocol.Hotfixes, protocol.Root)+s.hotfix, data)
	events[0].must = len(with) > 0
	if err := s.events.flush(ctx, with, events...); err != nil {
		return err
	}
	s.kept = rep
	s.page.tell()
	return nil
}

// landNext lands the oldest hotfix that was handed over, or hands it back. They go one at a
// time, because each can skip other checks.
func (s *stageHotfixes) landNext(ctx context.Context, config *Config, ref, head string) (busy bool, err error) {
	scan, err := s.repo.scan(s.branch, head)
	if err != nil {
		return false, err
	}
	s.cleanRequests(ctx, scan.stale)
	requests := scan.requests
	s.about = s.report.trackRequests(requests)
	was := s.report.Behind
	s.report.Behind = nil
	if len(requests) == 0 {
		return false, nil
	}
	u, err := s.repo.indexTips(s.branch, head, scan)
	if err != nil {
		return false, err
	}
	if err := s.learnPulls(ctx, config, u, requests); err != nil {
		return false, err
	}
	for _, q := range requests {
		if s.report.returned(q.id()) != nil {
			continue
		}
		v, err := s.approval(u, config, head, q)
		if err != nil {
			return false, err
		}
		if v != nil {
			v.Request, v.Time = q.id(), time.Now()
			if old := verdict(was, q.id()); old != nil && old.Why == v.Why {
				v.Time = old.Time
			}
			s.report.Behind = append(s.report.Behind, *v)
			continue
		}
		rules, rejected, err := s.repo.checkHotfix(ref, s.hotfix, head, &q)
		if err != nil {
			return false, err
		}
		why := rejected.why
		if rejected.missingSkipReason {
			why = fmt.Sprintf("it skips %s and doesn't say why. Add a trailer %s: with the reason", strings.Join(q.skipped, ", "), reasonTrailer)
		}
		if why == "" {
			if why, err = s.checkAnswers(rules, &q); err != nil {
				return false, err
			}
		}
		if why != "" {
			s.handBack(Verdict{Request: q.id(), Time: time.Now(), Why: why, Reason: ReasonHotfixRules})
			return true, nil
		}
		a, err := s.land(ctx, head, []Request{q})
		failed, _ := a.outcome.(*failedLanding)
		switch {
		case err != nil:
			return false, err
		case a.landed():
			s.events.record(Event{Kind: HotfixLanded, Landing: string(q.id()), Stage: s.hotfix, Commit: a.commits()[0], Branch: q.Branch, Title: q.Title, By: q.Author, Checks: q.skipped, Why: q.why, Run: string(a.run.ID), Base: a.run.Base})
		case len(a.conflicts) > 0:
			s.handBack(a.conflicts[0])
		case failed != nil:
			s.handBack(a.failureVerdict(failed.why, failed.output))
		}
		return true, nil // or the environment changed, and it goes on top of something else
	}
	return false, nil
}

// checkAnswers adds the submitted answers to the request and reports missing ones.
func (s *stageHotfixes) checkAnswers(rules hotfixRules, q *Request) (why string, err error) {
	if q.marker != "" {
		message, err := s.repo.git("log", "-1", "--format=%B", string(q.marker))
		if err != nil {
			return "", err
		}
		q.attested = readAttestation(message)
	}
	if open := q.attested.unanswered(rules.asks); len(open) > 0 {
		return fmt.Sprintf("a hotfix for %s needs answers that this lacks: %s Hand it over with trib land -hotfix %s, which says how to give them", s.hotfix, strings.Join(open, " "), s.hotfix), nil
	}
	return "", nil
}

// standsOn returns the promotions as they are while a hotfix can still land on top of head,
// or nil once the environment has changed since, or is about to.
func (l *lander) standsOn(ctx context.Context, head string) (*PromotionReport, error) {
	if err := l.repo.fetch(ctx, strings.TrimPrefix(l.main, remoteBranchRef(""))); err != nil {
		return nil, err
	}
	// Read the promotions first. The tag moves before one of them ends, so whoever sees no
	// active one here also sees what the last one put there.
	rep, busy, err := l.promoting(l.hotfix)
	if err != nil || busy {
		return nil, err
	}
	now, err := l.repo.newest(l.branch)
	if err != nil || now != head {
		return nil, err
	}
	_, running, err := l.repo.tag(Stage{Name: l.hotfix}.EnvironmentTag())
	if err != nil {
		return nil, err
	}
	if on, err := l.repo.contains(head, running); err != nil || !on {
		return nil, err
	}
	return &rep, nil
}

// retryHotfix lets a hotfix that was handed back have another go, once the branch has changed
// so that this may help. Nobody hands it over, so nobody can do that again.
func (l *lander) retryHotfix(head string, requests []Request) error {
	for _, q := range requests {
		v := l.report.returned(q.id())
		if !isHotfixBranch(q.Branch) || v == nil || l.retried == head {
			continue
		}
		l.retried = head
		if len(v.Checks) > 0 && !v.branchBroken() {
			continue // it is the hotfix that fails
		}
		_, err := l.repo.merge(head, q.SHA, l.branch)
		if isMergeConflict(err) {
			continue
		}
		if err != nil {
			return err
		}
		l.report.Returned = slices.DeleteFunc(l.report.Returned, func(o Verdict) bool { return o.Request == q.id() })
	}
	return nil
}

// byHand is what to add if a hotfix couldn't be merged into the main branch.
func (q Request) byHand(branch string) string {
	var fixes []string
	for _, fix := range q.mends {
		fixes = append(fixes, short(fix))
	}
	return fmt.Sprintf(". This is a hotfix, so %s needs it before the next promotion. Merge %s into a branch off %s by hand and land that, "+
		"or land a better fix that says %s: %s", branch, short(q.SHA), branch, hotfixTrailer, strings.Join(fixes, ", "))
}
