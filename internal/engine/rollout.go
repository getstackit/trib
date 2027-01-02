package engine

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/getstackit/trib/adapter"
	cfg "github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/git"
)

// notYetWait is how long trib leaves such a step alone, and later up to notYetMost. Tests set it.
var notYetWait, notYetMost = 15 * time.Second, 5 * time.Minute

// Rollout is how far a promotion is that takes several things, or a step.
type Rollout struct {
	Parts []string `json:"parts"` // steps and adapters, in order
	Done  int      `json:"done"`  // how many of them are
	// Running is a step from just before it starts until trib knows how it ended.
	Running string     `json:"running,omitempty"`
	Attempt string     `json:"attempt,omitempty"` // distinguishes even two starts of the same step at the same time
	Began   *time.Time `json:"began,omitempty"`   // when the next part, or the last wait, did
	Tries   int        `json:"tries,omitempty"`   // how often it said that it isn't done yet
	// Given has what the steps so far gave, by the variable that the next ones get it as.
	Given map[string]string `json:"given,omitempty"`
}

// runningSteps has what each stage's promotions run in this process.
type runningSteps struct {
	by map[string]*runningStep
	wg sync.WaitGroup
}

type runningStep struct {
	promotion, commit, name, attempt string

	key  EvidenceKey // what its answer is kept for, if others need it
	done func()      // tells the others that they can go on, if they do

	mu    sync.Mutex
	usual string // what to say about it while it runs
	waits string // or what it waits for
	ended *time.Time
	given map[string]string
	err   error
}

func (s *runningStep) say(waits string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waits = waits
}

func (s *runningStep) end(given map[string]string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := time.Now().UTC()
	s.given, s.err, s.ended = given, err, &at
}

func (s *runningStep) state() (why string, ended *time.Time, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cmp.Or(s.waits, s.usual), s.ended, s.err
}

// deploymentPlan chooses both the dispatch method and the steps from one
// revision. A candidate from before this stage had a deployment uses the
// branch's settings at acceptance. Keep that choice across restarts too.
func (p *promoter) deploymentPlan(config *Config, head string, stage Stage, now *Promotion) (*Config, Stage, error) {
	revision := cmp.Or(now.Plan, now.Commit)
	data, err := p.repo.git("cat-file", "blob", revision+":"+cfg.File)
	if err != nil {
		return nil, Stage{}, err
	}
	plan, err := cfg.ParseDeployment([]byte(data))
	if err != nil {
		return nil, Stage{}, err
	}
	deploy, err := plan.Stage(stage.Name)
	if err != nil || !deploy.Deploys() {
		if now.Plan != "" {
			return nil, Stage{}, fmt.Errorf("no deployment for %s in %s", stage.Name, short(revision))
		}
		revision, plan, deploy = head, config, stage
	}
	now.Plan = revision
	return plan, deploy, nil
}

// Losing a worker or timing out cannot tell us whether the step took effect.
type unknownStep struct{ error }

func isUnknownStep(err error) bool {
	_, ok := errors.AsType[*unknownStep](err)
	return ok
}

// rollOut takes a promotion on until it has to wait. Before a step starts, it writes that down
// where the next trib watch finds it, since a step has an effect and can't just run again.
func (p *promoter) rollOut(ctx context.Context, plan *Config, ref string, stage Stage, parts []string, rep PromotionReport, now Promotion) error {
	var err error
	r := Rollout{Parts: parts}
	if now.Rollout != nil {
		r = *now.Rollout
	}
	now.Rollout = &r
	at := time.Now().UTC()
	last := p.steps.by[stage.Name]
	if last != nil && last.promotion != now.ID {
		if _, ended, _ := last.state(); ended == nil {
			// Two at once could undo each other's work, and stopping one leaves it half done.
			now.Why = fmt.Sprintf("waits until %s has ended, which still runs for %s", last.name, short(last.commit))
			return p.keep(ctx, stage, &rep, now)
		}
		delete(p.steps.by, stage.Name)
		last = nil
	}
	switch {
	case last != nil && r.Running != "" && r.Attempt == last.attempt:
		why, ended, err := last.state()
		if ended == nil {
			now.Why = why
			return p.keep(ctx, stage, &rep, now)
		}
		if ctx.Err() != nil {
			return nil // it was cut off, and the next trib watch says so
		}
		r.Running, r.Attempt = "", ""
		switch late := untold(err); {
		case err == nil:
			r.take(last.name, last.given)
			now.Why, now.URL = "", cmp.Or(last.given["url"], now.URL)
		case isUnknownStep(err):
			now.unknown(last.name+": "+err.Error(), at)
		case late != nil:
			r.Tries++
			now.Why = last.name + " isn't done yet"
			if late.Said != "" {
				now.Why += ": " + late.Said
			}
		default:
			now.end(PromotionStateFailed, last.name+": "+err.Error(), at)
		}
	case r.Running != "":
		if plan.Shared(r.Running) {
			if _, _, ok, err := p.answered(plan, r.Running, now.Commit, r.Given); err != nil {
				return err
			} else if ok {
				r.Running, r.Attempt = "", "" // the answer was kept just before trib watch was replaced
				break
			}
		}
		now.unknown(fmt.Sprintf("trib watch was replaced while %s ran, so nobody can tell how that ended; look there before you promote again", r.Running), at)
	}
	for now.Ended == nil {
		if r.Began == nil {
			r.Began = &at
		}
		if r.Done >= len(r.Parts) {
			// What a step says can go by what was promoted, so that has to be known first.
			if err := p.keep(ctx, stage, &rep, now); err != nil {
				return err
			}
			if err := p.confirm(ctx, ref, stage, &now); err != nil {
				return err
			}
			break
		}
		name := r.Parts[r.Done]
		if !plan.IsStep(name) {
			// Record the previous step's result and the adapter's Since before
			// calling it. A restart during that call can then resume the poll.
			if err := p.keep(ctx, stage, &rep, now); err != nil {
				return err
			}
			if p.deployPart(ctx, name, stage, &now) {
				continue
			}
			break
		}
		vars := []string{"TRIB_COMMIT=" + now.Commit, "TRIB_STAGE=" + stage.Name, "TRIB_FROM=" + now.From, "TRIB_PROMOTION=" + now.ID}
		vars = append(vars, now.variables()...)
		given := r.Given
		var key EvidenceKey
		if plan.Shared(name) {
			// Its answer goes for every stage, so it doesn't hear which one this is for.
			vars, given = vars[:1], givenTo(plan, name, r.Given)
			var known map[string]string
			var ok bool
			if key, known, ok, err = p.answered(plan, name, now.Commit, r.Given); err != nil {
				return err
			}
			if ok {
				r.take(name, known)
				continue
			}
		}
		limit := plan.Steps[name].Longest()
		left := limit - time.Since(*r.Began)
		if left <= 0 {
			now.end(PromotionStateFailed, fmt.Sprintf("%s took more than %s: %s", name, limit, now.Why), at)
			break
		}
		if r.Tries > 0 && last != nil && last.name == name {
			_, ended, _ := last.state()
			if time.Since(*ended) < min(max(time.Since(*r.Began)/10, notYetWait), notYetMost) {
				break
			}
		}
		done := func() {}
		if key != "" {
			var other *maker
			if done, other = p.makers.begin(name, stage.Name); other != nil {
				now.Why = fmt.Sprintf("waits for %s, which runs for %s", name, other.who)
				break
			}
			// Whoever ran it may have been done since.
			if _, _, ok, err := p.answered(plan, name, now.Commit, r.Given); err != nil || ok {
				done()
				if err != nil {
					return err
				}
				continue
			}
		}
		// Git treats an identical target as up to date even with a lease.
		// Give each attempt its own report and only consume its own result.
		r.Running, r.Attempt, now.Started = name, rand.Text(), true
		if r.Tries == 0 {
			now.Why = name + " is running"
		}
		if err := p.keep(ctx, stage, &rep, now); err != nil {
			done()
			return err
		}
		s := &runningStep{attempt: r.Attempt, promotion: now.ID, commit: now.Commit, name: name, key: key, done: done, usual: now.Why}
		p.startStep(ctx, stage, plan.Steps[name], s, vars, given, left)
		return nil
	}
	if ctx.Err() != nil {
		return nil
	}
	return p.keep(ctx, stage, &rep, now)
}

// Gave lists what the steps gave, such as a package's version, apart from addresses, which are
// for following a deployment.
func (r *Rollout) Gave() (gave []string) {
	if r == nil {
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(r.Given)) {
		if !strings.HasSuffix(name, "_url") {
			gave = append(gave, strings.ReplaceAll(name, "_", " ")+" "+r.Given[name])
		}
	}
	return gave
}

func (r *Rollout) next() { r.Done, r.Began, r.Tries = r.Done+1, nil, 0 }

// take adds what a step gave.
func (r *Rollout) take(name string, given map[string]string) {
	if len(given) > 0 {
		all := maps.Clone(r.Given) // an older report can have the same map
		if all == nil {
			all = map[string]string{}
		}
		for value, is := range given {
			all[cfg.Variable(name, value)] = is
		}
		r.Given = all
	}
	r.next()
}

func (p *promoter) startStep(ctx context.Context, stage Stage, step cfg.Step, s *runningStep, vars []string, given map[string]string, left time.Duration) {
	if p.steps.by == nil {
		p.steps.by = map[string]*runningStep{}
	}
	p.steps.by[stage.Name] = s
	p.steps.wg.Go(func() {
		limited, cancel := context.WithTimeoutCause(ctx, left, fmt.Errorf("it took more than %s, so trib stopped it", step.Longest()))
		defer cancel()
		answer, err := p.runStep(limited, s.name, step, s.commit, vars, given, s.say)
		if err != nil && limited.Err() != nil {
			err = &unknownStep{context.Cause(limited)}
		}
		if err == nil && s.key != "" {
			p.keepAnswer(ctx, s.name, stepAnswer{s.key, answer, s.commit, time.Now().UTC()})
		}
		s.end(answer, err)
		s.done()
	})
}

// deployPart asks an adapter that is one of several parts, and says whether it is done.
func (p *promoter) deployPart(ctx context.Context, name string, stage Stage, now *Promotion) (done bool) {
	r := now.Rollout
	var answer adapter.DeployAnswer
	err := p.repo.askAdapter(ctx, "trib-deploy-"+name, adapter.DeployRequest{Version: adapter.Version, Ask: "deploy",
		Stage: stage.Name, Commit: now.Commit, Since: *r.Began, With: now.With}, &answer)
	if ctx.Err() != nil {
		return false
	}
	at := time.Now().UTC()
	waited := at.Sub(*r.Began)
	if err == nil {
		now.Jobs = answer.Jobs
	}
	switch {
	case err != nil:
		now.Why = name + ": " + err.Error()
		if r.Tries == 0 && waited > silentLimit {
			now.unknown(now.Why, at)
		}
	case answer.State == adapter.Failed:
		now.URL = cmp.Or(answer.URL, now.URL)
		now.end(PromotionStateFailed, name+": "+cmp.Or(answer.Why, "it failed"), at)
	case answer.State == adapter.Deployed:
		now.Started, now.Why, now.URL = true, "", cmp.Or(answer.URL, now.URL)
		r.next()
		return true
	default:
		now.Started, now.Why, now.URL, r.Tries = true, name+" is deploying", answer.URL, 1
		if answer.Why != "" {
			now.Why = name + ": " + answer.Why
		}
	}
	if now.Ended == nil && waited > deployLimit {
		now.unknown(fmt.Sprintf("it took more than %s: %s", deployLimit, now.Why), at)
	}
	return false
}

// confirm ends a rollout whose parts are done once the environment says that it runs the commit.
func (p *promoter) confirm(ctx context.Context, ref string, stage Stage, now *Promotion) error {
	// What it said before everything was done says nothing about this.
	runs, err := p.lately(ctx, ref, stage, *now.Rollout.Began, now.Commit)
	if err != nil || runs == nil {
		return err // it takes a step, and other stages shouldn't wait for that
	}
	at := time.Now().UTC()
	switch {
	case ctx.Err() != nil:
		return nil
	case runs.err != nil:
		now.Why = runs.err.Error()
	case runs.commit != now.Commit:
		now.Why = fmt.Sprintf("everything ran, but the environment says that it runs %s", short(runs.commit))
	default:
		now.end(PromotionStateDone, "", at)
		return nil
	}
	if at.Sub(*now.Rollout.Began) > deployLimit {
		now.unknown(fmt.Sprintf("it took more than %s: %s", deployLimit, now.Why), at)
	}
	return nil
}

// keep writes down where a promotion is, if that is news.
func (p *promoter) keep(ctx context.Context, stage Stage, rep *PromotionReport, now Promotion) error {
	i := slices.IndexFunc(rep.Past, func(o Promotion) bool { return o.ID == now.ID })
	was := rep.Past[i]
	if reflect.DeepEqual(was, now) {
		return nil
	}
	if was.State != now.State || was.Why != now.Why {
		fmt.Fprintf(p.out, "%s: %s\n", stage.Name, now)
	}
	if now.Rollout != nil {
		// The caller may advance it again before the next poll.
		saved := *now.Rollout
		now.Rollout = &saved
	}
	// A delayed completion can read the tag after another watcher has
	// already finished a rollback. Lease the report and tag together.
	var with git.Transaction
	if was.State != PromotionStateDone && now.State == PromotionStateDone {
		tag := stage.EnvironmentTag()
		raw, running, err := p.repo.tag(tag)
		if err != nil {
			return err
		}
		if running != now.Commit {
			with = append(with, git.Update(git.Tag(tag), raw, now.Commit))
		}
	}
	rep.Past[i] = now
	if err := p.report(ctx, stage, rep, with...); err != nil {
		rep.Past[i] = was
		return err
	}
	if len(with) != 0 {
		fmt.Fprintf(p.out, "%s is now running %s\n", stage.Name, short(now.Commit))
	}
	// Only the watcher that recorded success can send the notification.
	if was.State != PromotionStateDone && now.State == PromotionStateDone && p.after != nil {
		p.after(stage.Name, now)
	}
	return nil
}
