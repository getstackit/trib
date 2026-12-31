package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/protocol"

	cfg "github.com/getstackit/trib/internal/config"
)

// A promotion goes through the repository, like all that trib says. Whoever decides puts
// an Ask under a ref, and the machine that runs trib watch has an adapter deploy it. So
// deciding takes no access to that machine or to where things run, and what came of it
// is there even if trib deploys itself and starts again halfway.

const (
	// AskFresh is how old a promotion can be when trib first sees it. Nobody expects one
	// from yesterday to start because a machine is back.
	AskFresh = 15 * time.Minute
	// deployLimit is how long a deployment gets.
	deployLimit = 30 * time.Minute
	// silentLimit is how long the adapter can fail to answer before a deployment starts.
	silentLimit = 5 * time.Minute
	// keepPromotions is how many a report has. It is the history of an environment, and
	// some get dozens a day.
	keepPromotions = 1000
	// strayEvery is how often trib asks whether everything still runs what was promoted.
	strayEvery = 2 * time.Minute
)

// Ask is what a person decided: to put this commit in place of that one.
type Ask struct {
	Commit string    `json:"commit"`
	From   string    `json:"from"` // what they saw running there, or empty if that wasn't known
	By     string    `json:"by"`   // who they said they are
	Time   time.Time `json:"time"`
	// Automatic says that trib asked by itself, because the stage says so.
	Automatic bool `json:"automatic,omitempty"`
	// With has what the stage asks for, by name, such as a version.
	With map[string]string `json:"with,omitempty"`
}

// mostAsked is how long each can be. Every clone of the repository gets them with the
// promotions, so a text such as release notes belongs where the release is.
const mostAsked = 200

// lacks says what is wrong with what somebody said, by what the stage asks for.
func (a Ask) lacks(stage Stage) string {
	for _, name := range stage.Asks {
		value := a.With[name]
		if strings.TrimSpace(value) == "" {
			return fmt.Sprintf("%s asks for %s; say each with -with, such as -with %s=...", stage.Name, strings.Join(stage.Asks, " and "), name)
		}
		if len(value) > mostAsked || strings.ContainsFunc(value, unicode.IsControl) {
			return fmt.Sprintf("%s has to be one line of at most %d bytes; keep longer texts where the release is", name, mostAsked)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(a.With)) {
		if !slices.Contains(stage.Asks, name) {
			return fmt.Sprintf("%s doesn't ask for %s", stage.Name, name)
		}
	}
	return ""
}

// variables is what the steps get of that.
func (a Ask) variables() (vars []string) {
	for _, name := range slices.Sorted(maps.Keys(a.With)) {
		vars = append(vars, cfg.AskedVariable(name)+"="+a.With[name])
	}
	return vars
}

// Said lists that for people.
func (a Ask) Said() (said []string) {
	for _, name := range slices.Sorted(maps.Keys(a.With)) {
		said = append(said, name+" "+a.With[name])
	}
	return said
}

type PromotionState string

const (
	PromotionStateDeploying PromotionState = "deploying"
	PromotionStateDone      PromotionState = "done"
	PromotionStateFailed    PromotionState = "failed"
	PromotionStateRefused   PromotionState = "refused"
)

// Promotion is an Ask and what came of it.
type Promotion struct {
	Ask
	Jobs   []adapter.DeployJob `json:"jobs,omitempty"`
	ID     string              `json:"id"`               // of the commit that holds the Ask
	Review *PromotionReview    `json:"review,omitempty"` // hook evidence at the decision
	Plan   string              `json:"plan,omitempty"`   // commit supplying the deployment instructions
	// State is deploying, done, failed or refused. Done means that it runs there, and
	// not that it passed the stage's checks.
	Uncertain bool           `json:"uncertain,omitempty"` // failed with unknown effects, requires a person to resume
	State     PromotionState `json:"state"`
	Why       string         `json:"why,omitempty"`
	URL       string         `json:"url,omitempty"`     // where to follow the deployment
	Accepted  time.Time      `json:"accepted"`          // when trib saw it
	Started   bool           `json:"started,omitempty"` // whether the adapter has begun
	Rollout   *Rollout       `json:"rollout,omitempty"` // how far that is, if it takes steps
	Ended     *time.Time     `json:"ended,omitempty"`
}

// PromotionReport is what the machine that deploys last said about a stage.
type PromotionReport struct {
	revision string            // the exact report read, for the next conditional update
	Reviews  []PromotionReview `json:"reviews,omitempty"` // current promotion checks, newest first
	Past     []Promotion       `json:"past"`              // newest first
	// Strays are the services that run something else than the last promotion put there.
	Strays []Stray `json:"strays,omitempty"`
	// Held are deployments that something else started and that wait for a person.
	Held []HeldDeployment `json:"held,omitempty"`
	// Hotfix is the last one that landed. Landing one changes this report, so of a hotfix and
	// a promotion at the same time, the second always finds out about the first.
	Hotfix string `json:"hotfix,omitempty"`
}

// HeldDeployment is one that the cloud doesn't carry out until a person approves it there.
type HeldDeployment struct {
	Service string `json:"service"`
	Commit  string `json:"commit"`
	URL     string `json:"url,omitempty"`
}

func (h HeldDeployment) String() string {
	return strings.TrimSpace(fmt.Sprintf("a deployment of %s for %s, which trib didn't start, waits for a person's approval there %s", short(h.Commit), h.Service, h.URL))
}

// Stray is a service that runs a commit that nobody promoted, as after a change to its
// settings that made a tool deploy it again.
type Stray struct {
	Service string    `json:"service"`
	Commit  string    `json:"commit"`
	Wants   string    `json:"wants"` // what was promoted
	Since   time.Time `json:"since"` // when trib noticed
}

func (s Stray) String() string {
	return fmt.Sprintf("%s runs %s there, which nobody promoted; the last promotion was of %s", s.Service, short(s.Commit), short(s.Wants))
}

func (r Repo) promotions(stage string) (rep PromotionReport, err error) {
	ref := protocol.Done + stage
	rep.revision, err = r.ref(ref)
	if err == nil && rep.revision != "" {
		err = r.readReportAt(ref, rep.revision, &rep)
	}
	return rep, err
}

// ask records that somebody decided to promote a commit, and returns the ID of that.
func (t *Trib) ask(ctx context.Context, stage string, a Ask) (string, error) {
	data, err := json.Marshal(a)
	if err != nil {
		return "", err
	}
	if err := t.repo.publish(ctx, protocol.Asked+stage, string(data), true); err != nil {
		return "", fmt.Errorf("couldn't ask for it, so nothing was promoted. If only branches can be pushed from here, promote it on trib's page: %w", err)
	}
	return t.repo.ref(protocol.Asked + stage)
}

type PromoteOptions struct {
	Branch string
	Stage  string
	Commit string
	From   string
	With   map[string]string // what the stage asks for
	Wait   WaitOptions
}

// PromotionPreview describes what would change, and whether TRIB can
// deploy it from this checkout. A preview never requests a deployment.
type PromotionPreview struct {
	*Manifest
	Shared      bool
	DeployError error // why there is no deploy adapter, if any
}

func (t *Trib) PreviewPromotion(ctx context.Context, opts PromoteOptions) (*PromotionPreview, error) {
	ref, shared, err := t.sync(ctx, opts.Branch)
	if err != nil {
		return nil, err
	}
	m, err := t.Manifest(ref, opts.Stage, opts.Commit)
	if err != nil {
		return nil, err
	}
	_, err = t.deploys(ref, opts.Stage)
	return &PromotionPreview{Manifest: m, Shared: shared, DeployError: err}, nil
}

// CheckAnswers checks the values supplied for this review before forwarding them to the watcher.
func (m *Manifest) CheckAnswers(with map[string]string) string {
	return Ask{With: with}.lacks(Stage{Name: m.Stage, Asks: m.Asks})
}

// LastPromotion returns the most recent attempt, or nil if there was none.
func (t *Trib) LastPromotion(stage string) (*Promotion, error) {
	rep, err := t.repo.promotions(stage)
	if err != nil || len(rep.Past) == 0 {
		return nil, err
	}
	return &rep.Past[0], nil
}

// Promote checks what is running against From before asking the watcher
// to deploy the requested commit. Use PreviewPromotion to inspect it first.
func (t *Trib) Promote(ctx context.Context, opts PromoteOptions) error {
	branch, stage, commit, from := opts.Branch, opts.Stage, opts.Commit, opts.From
	wait := opts.Wait
	if from == "" {
		return errors.New("say what this promotion replaces with -from")
	}
	m, err := t.PreviewPromotion(ctx, opts)
	if err != nil {
		return err
	}
	if commit == "" {
		return errors.New("say which commit to promote, such as trib promote -from 1a2b3c4d production 5e6f7a8b; without -from, trib promote shows what there is")
	}
	if !m.Shared {
		return fmt.Errorf("promoting needs a remote named %s, where trib watch hears of it", remoteName)
	}
	if m.DeployError != nil {
		return m.DeployError
	}
	if m.Refused != "" {
		return errors.New(m.Refused)
	}
	if from == "unknown" {
		from = ""
	} else if from, err = t.repo.commit(from); err != nil {
		return err
	}
	if from != m.From {
		return fmt.Errorf("%s runs %s now, so look again with trib promote %s", stage, short(m.From), stage)
	}
	who, _ := t.repo.git("var", "GIT_AUTHOR_IDENT")
	who, _, _ = strings.Cut(who, " <")
	asked := Ask{Commit: m.To.SHA, From: m.From, By: who, Time: time.Now(), With: opts.With}
	if why := m.CheckAnswers(asked.With); why != "" {
		return errors.New(why)
	}
	rep, err := t.repo.promotions(stage)
	if err != nil {
		return err
	}
	var id string
	if waiting, last, err := t.asked(stage); err != nil {
		return err
	} else if waiting != "" && last.Commit == asked.Commit && maps.Equal(last.With, asked.With) && rep.answer(waiting).Ended == nil && time.Since(last.Time) < deployLimit {
		id = waiting // the same command goes on waiting
	} else if len(rep.Past) > 0 && m.From == m.To.SHA && rep.Past[0].State == PromotionStateDone && len(rep.Strays) == 0 {
		fmt.Fprintf(t.out, "%s already runs %s\n", stage, short(m.To.SHA))
		return nil
	} else if id, err = t.ask(ctx, stage, asked); err != nil {
		return err
	} else {
		fmt.Fprintf(t.out, "asked for %s on %s\n", short(m.To.SHA), stage)
	}
	if wait.NoWait {
		fmt.Fprintf(t.out, "not waiting; trib status says how it goes\n")
		return nil
	}
	ctx, cancel := wait.context(ctx)
	defer cancel()
	return t.awaitPromotion(ctx, branch, stage, m.To.SHA, id, wait.Interval)
}

// ErrRefused and ErrPromoting end trib promote if its answer isn't yes.
const (
	ErrRefused   RejectionError = "it wasn't promoted"
	ErrPromoting PendingError   = "still under way; run the same command again to go on waiting"
)

// asked returns the last Ask for a stage, and its ID.
func (t *Trib) asked(stage string) (id string, a Ask, err error) {
	if id, err = t.repo.ref(protocol.Asked + stage); err != nil || id == "" {
		return "", a, err
	}
	return id, a, t.repo.readReportAt(protocol.Asked+stage, id, &a)
}

// answer returns what came of an Ask, which is empty if nothing did yet.
func (r PromotionReport) answer(id string) Promotion {
	if i := slices.IndexFunc(r.Past, func(p Promotion) bool { return p.ID == id }); i >= 0 {
		return r.Past[i]
	}
	return Promotion{}
}

// deploys says why trib can't put anything in a stage's environment, if it can't.
func (t *Trib) deploys(ref, name string) (Stage, error) {
	config, err := t.repo.config(ref)
	if err != nil {
		return Stage{}, err
	}
	stage, err := config.Stage(name)
	if err != nil {
		return Stage{}, err
	}
	if !stage.Deploys() {
		return stage, fmt.Errorf("trib doesn't deploy to %s: its stage in %s names no step or adapter with deploy", name, cfg.File)
	}
	return stage, nil
}

// PreviewPromotion already fetched the repository. Leave the full fetch
// timestamp alone when polling a subset of refs.
func (r Repo) fetchPromotion(ctx context.Context, branch string) error {
	return r.fetchRefs(ctx, fetchArgs(branch, protocol.PromotionRefspecs()))
}

func (t *Trib) awaitPromotion(ctx context.Context, branch, stage, commit, id string, every time.Duration) error {
	progress := pollProgress{out: t.out}
	for {
		err := t.repo.fetchPromotion(ctx, branch)
		if err == nil {
			var rep PromotionReport
			if rep, err = t.repo.promotions(stage); err == nil {
				p := rep.answer(id)
				switch p.State {
				case "":
					progress.say("waiting for trib watch to pick it up")
				case PromotionStateDeploying:
					progress.say(fmt.Sprint(p))
				case PromotionStateDone:
					s, err := t.stageNow(remoteBranchRef(branch), stage)
					switch {
					case err != nil:
						return err
					case s.State == StageStateFailed:
						fmt.Fprintf(t.out, "%s runs %s, but it fails its checks there; trib explain has the output\n", stage, short(commit))
						if p.From != "" && p.From != commit {
							fmt.Fprintf(t.out, "to go back:\n  trib promote -from %s %s %s\n", short(commit), stage, short(p.From))
						}
						return ErrChecksFailed
					case s.State == StageStateWaiting && s.Waiting != "" && s.Environment.Running == commit:
						// The preceding stage may still be checking this commit.
						fmt.Fprintf(t.out, "%s runs %s; it hasn't passed there yet: %s\n", stage, short(commit), s.Waiting)
						return nil
					case s.State == StageStatePassed && s.Environment.Running == commit:
						fmt.Fprintf(t.out, "%s runs %s, and it passed there\n", stage, short(commit))
						return nil
					}
					progress.say(fmt.Sprintf("%s runs %s, and trib is checking it", stage, short(commit)))
				case PromotionStateFailed, PromotionStateRefused:
					fallthrough
				default:
					fmt.Fprintln(t.out, p)
					return ErrRefused
				}
			}
		}
		if err != nil && ctx.Err() == nil {
			progress.say(fmt.Sprintf("can't tell how it goes: %v", err))
		}
		pause(ctx, every)
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return ErrPromoting
			}
			return ctx.Err()
		}
	}
}

func (t *Trib) stageNow(ref, name string) (*StageSnapshot, error) {
	head, err := t.repo.commit(ref)
	if err != nil {
		return nil, err
	}
	config, err := t.repo.config(head)
	if err != nil {
		return nil, err
	}
	stage, err := config.Stage(name)
	if err != nil {
		return nil, err
	}
	return t.stageSnapshot(head, config, stage)
}

func (p Promotion) String() string {
	who := ""
	if p.By != "" {
		who = ", asked by " + p.By
	}
	s := map[PromotionState]string{
		PromotionStateDeploying: "deploying " + short(p.Commit),
		PromotionStateDone:      "deployed " + short(p.Commit),
		PromotionStateFailed:    "deploying " + short(p.Commit) + " failed",
		PromotionStateRefused:   short(p.Commit) + " was refused",
	}[p.State]
	s += who
	if p.Ended != nil {
		s += ", " + p.Ended.Local().Format("2006-01-02 15:04")
	}
	if p.Why != "" {
		s += ": " + p.Why
	}
	if p.URL != "" && p.State != PromotionStateDone {
		s += "\n  " + p.URL
	}
	return s
}

// promoter carries out what people ask for. It works apart from the rest of Watch, because
// going back can't wait for checks to finish, or until production answers again.
type promoter struct {
	*Trib
	branch string

	told      bool      // the page says that somebody asked for something
	collected time.Time // when it last said what

	notifications *hooks
	after         func(string, Promotion)
	hooks         promotionHooks
	steps         runningSteps
	strayed       map[string]time.Time // when it last looked for strays, by stage
}

// startPromoting does that until ctx is cancelled. The returned function waits for the end.
func (t *Trib) startPromoting(ctx context.Context, branch string, every time.Duration, notifications *hooks) (wait func()) {
	p := &promoter{Trib: t.watchTask(t.backend), branch: branch, notifications: notifications}
	var asked bell // nobody rings it without a page
	if p.page != nil {
		asked = p.page.asked
	}
	poll := pollLoop{stagger: every * 2 / 3, every: every, wake: asked, problem: "can't promote"}
	stop := poll.start(ctx, p.out, func(woken bool) (bool, error) {
		if woken {
			p.told = true
		}
		return false, p.round(ctx, every)
	})
	return func() {
		stop()
		p.hooks.wg.Wait()
		p.steps.wg.Wait()
	}
}

func (p *promoter) round(ctx context.Context, every time.Duration) error {
	ref := remoteBranchRef(p.branch)
	config, err := p.repo.config(ref)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(config.Stages, func(s Stage) bool { return s.Deploys() || s.Promotion != nil }) {
		return nil
	}
	// The rest of Watch fetches too, unless it is busy with something.
	if p.page.recentFetch(p.repo, every) {
		// what is here is new enough
	} else if err := p.repo.fetch(ctx, p.branch); err != nil {
		return err
	}
	// The fetch may have introduced a required hook. Use one revision for
	// the policy, the checks and the decision to accept a new request.
	head, err := p.repo.commit(ref)
	if err != nil {
		return err
	}
	config, err = p.repo.config(head)
	if err != nil {
		return err
	}
	p.after = nil
	if name := config.Hooks["promoted"].Use; name != "" && p.notifications != nil {
		p.after = func(stage string, done Promotion) {
			p.notifications.promoted(ctx, config, name, head, p.branch, stage, done)
		}
	}
	hooks := hookRound{results: p.hooks.collect()}
	var errs []error
	if err := p.collect(ctx, config); err != nil {
		errs = append(errs, err)
	}
	for _, stage := range config.Stages {
		if p.events.takenOver(promotionPart(stage.Name)) {
			continue
		}
		if stage.Promotion != nil {
			if err := p.reviewStage(ctx, config, head, stage, &hooks); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", stage.Name, err))
				continue
			}
		}
		if stage.Deploys() {
			err := p.askItself(ctx, config, head, stage)
			if err == nil {
				err = p.advance(ctx, config, head, stage)
			}
			if err == nil {
				err = p.findStrays(ctx, config, stage)
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", stage.Name, err))
			}
		}
	}
	p.startHooks(ctx, hooks.jobs)
	return errors.Join(errs...)
}

// lastDeployment skips requests that never replaced anything. Stop at the
// latest accepted request, even if older reports left a deployment open.
func (r PromotionReport) lastDeployment() *Promotion {
	for i := range r.Past {
		if r.Past[i].State != PromotionStateRefused {
			return &r.Past[i]
		}
	}
	return nil
}

func (r PromotionReport) active() *Promotion {
	if last := r.lastDeployment(); last != nil && last.State == PromotionStateDeploying && last.Ended == nil {
		return last
	}
	return nil
}

func (r *PromotionReport) record(now Promotion) {
	r.Past = append([]Promotion{now}, r.Past...)
	if len(r.Past) > keepPromotions {
		// Trim many at once, because an event carries the whole list when
		// some go. Even a long run of refusals must leave the deployment.
		last := r.lastDeployment()
		r.Past = r.Past[:keepPromotions*9/10]
		if last != nil && r.lastDeployment() == nil {
			r.Past = append(r.Past, *last)
		}
	}
}

// consider answers a new request. Only accepting it replaces a deployment.
// advance saves an acceptance together with its plan before starting it.
func (p *promoter) consider(ctx context.Context, config *Config, ref string, stage Stage, rep *PromotionReport, id string, asked Ask) error {
	now := Promotion{Ask: asked, ID: id, State: PromotionStateDeploying, Accepted: time.Now().UTC()}
	why, err := p.refuse(config, ref, stage, asked)
	if err != nil {
		return err
	}
	if asked.Automatic && rep.needsReview() {
		why = "check the previous deployment and promote by hand before automatic deployments resume"
	}
	if why == "" && stage.Promotion != nil {
		review, err := p.repo.reviewPromotion(ref, *rep, asked.From, asked.Commit)
		if err != nil {
			return err
		}
		if review.Commit != "" {
			now.Review = &review
		}
		var checking bool
		why, checking = review.block(stage)
		if checking {
			return nil // never accept while waiting, recheck From and freshness next poll
		}
	}
	if why != "" {
		now.end(PromotionStateRefused, why, time.Now().UTC())
	} else {
		if active := rep.active(); active != nil {
			active.end(PromotionStateFailed, "somebody asked for "+short(asked.Commit)+" instead", time.Now().UTC())
		}
		rep.Strays = nil
	}
	rep.record(now)
	if now.Ended != nil {
		fmt.Fprintf(p.out, "%s: %s\n", stage.Name, now)
		return p.report(ctx, stage, rep)
	}
	return nil
}

// advance considers the latest request and follows the active deployment,
// even while a later request waits for review or after it was refused.
func (p *promoter) advance(ctx context.Context, config *Config, ref string, stage Stage) error {
	id, asked, err := p.asked(stage.Name)
	if err != nil {
		return err
	}
	rep, err := p.repo.promotions(stage.Name)
	if err != nil {
		return err
	}
	if id != "" && rep.answer(id).ID == "" {
		if err := p.consider(ctx, config, ref, stage, &rep, id, asked); err != nil {
			return err
		}
	}
	active := rep.active()
	if active == nil {
		return nil
	}
	now := *active
	// Current policy decides whether to accept. The candidate decides how
	// to deploy, including when it needs just one adapter.
	unplanned := now.Plan == ""
	plan, deploy, err := p.deploymentPlan(config, ref, stage, &now)
	if err != nil {
		return err
	}
	if unplanned {
		// Also pin the plan of an older watcher's unfinished promotion.
		if now.Started && now.Rollout == nil && plan.RollsOut(deploy) {
			now.unknown("an adapter already started this deployment; check it before starting the candidate's steps", time.Now().UTC())
		}
		if err := p.keep(ctx, stage, &rep, now); err != nil {
			return err
		}
		if now.Ended != nil {
			return nil
		}
		fmt.Fprintf(p.out, "%s: %s\n", stage.Name, now)
	}
	if now.Rollout != nil || plan.RollsOut(deploy) {
		return p.rollOut(ctx, plan, ref, stage, plan.InOrder(deploy.Deploy), rep, now)
	}
	observation := deploymentObservation{adapter: deploy.Deploy[0]}
	observation.deployErr = p.repo.askAdapter(ctx, "trib-deploy-"+observation.adapter, adapter.DeployRequest{Version: adapter.Version, Ask: "deploy",
		Stage: stage.Name, Commit: now.Commit, Since: now.Accepted, With: now.With}, &observation.answer)
	if ctx.Err() != nil {
		return nil // whoever comes next goes on from here
	}
	observation.waited = time.Since(now.Accepted)
	if observation.deployErr == nil && observation.answer.State == adapter.Deployed {
		runs, err := p.lately(ctx, ref, stage, now.Accepted, now.Commit)
		if err != nil || runs == nil {
			return err // it takes a step, and other stages shouldn't wait for that
		}
		observation.running, observation.runningErr = runs.commit, runs.err
	}
	return p.keep(ctx, stage, &rep, now.observed(observation, time.Now().UTC()))
}

// findStrays asks now and then whether every service still runs what was promoted, and whether
// anything waits there. It only
// says so if not: somebody may have had a reason.
func (p *promoter) findStrays(ctx context.Context, config *Config, stage Stage) error {
	if time.Since(p.strayed[stage.Name]) < strayEvery {
		return nil
	}
	rep, err := p.repo.promotions(stage.Name)
	if err != nil {
		return err
	}
	last := rep.lastDeployment()
	if last == nil || last.State != PromotionStateDone {
		return nil
	}
	if p.strayed == nil {
		p.strayed = map[string]time.Time{}
	}
	p.strayed[stage.Name] = time.Now()
	var services []adapter.Service
	for _, name := range stage.Deploy {
		if config.IsStep(name) {
			continue
		}
		var answer adapter.RunningAnswer
		if err := p.repo.askAdapter(ctx, "trib-deploy-"+name, adapter.RunningRequest{Version: adapter.Version, Ask: "running", Stage: stage.Name}, &answer); err != nil {
			return nil // not every adapter can tell, and a promotion shows what else is wrong
		}
		services = append(services, answer.Services...)
	}
	wants := last.Commit
	var strays []Stray
	var held []HeldDeployment
	for _, s := range services {
		// Where trib deploys by itself, the cloud's own tries are only in the way.
		if s.Held != nil && !stage.Automatic {
			held = append(held, HeldDeployment{s.Name, s.Held.Commit, s.Held.URL})
		}
		if s.Commit == wants {
			continue
		}
		stray := Stray{s.Name, s.Commit, wants, time.Now().UTC()}
		if i := slices.IndexFunc(rep.Strays, func(o Stray) bool { return o.Service == s.Name && o.Commit == s.Commit && o.Wants == wants }); i >= 0 {
			stray = rep.Strays[i]
		} else {
			fmt.Fprintf(p.out, "%s: %s\n", stage.Name, stray)
		}
		strays = append(strays, stray)
	}
	if slices.Equal(strays, rep.Strays) && slices.Equal(held, rep.Held) {
		return nil
	}
	rep.Strays, rep.Held = strays, held
	return p.report(ctx, stage, &rep)
}

func promotionPart(stage string) string {
	return strings.TrimPrefix(protocol.Done, protocol.Root) + stage
}

// promotionEvent replaces the exact report that somebody read, or nothing.
func promotionEvent(stage string, report []byte, lease *reportLease) Event {
	e := changing(nil, promotionPart(stage), report)[0]
	e.must, e.lease = true, lease
	return e
}

// A newer watcher can also have an older copy of the report. Neither one may
// undo an accepted request or a running step it hasn't seen. Keep the lease
// across retries of the event push, and advance it only on success.
func (p *promoter) report(ctx context.Context, stage Stage, rep *PromotionReport) error {
	data, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	lease := reportLease{old: rep.revision}
	err = p.events.flush(ctx, nil, promotionEvent(stage.Name, data, &lease))
	if err == nil {
		rep.revision = lease.next
	}
	p.page.tell()
	return err
}

// refuse says why something can't be promoted, if it can't. Whoever asked was told the same,
// but anyone who can push could have asked in another way.
func (p *promoter) refuse(config *Config, ref string, stage Stage, a Ask) (string, error) {
	if !isID(a.Commit) {
		return "it doesn't name a commit in full", nil
	}
	if age := time.Since(a.Time); age > AskFresh || age < -AskFresh {
		return "it was asked for at " + a.Time.Local().Format("2006-01-02 15:04") + ", so look again and ask again", nil
	}
	if why := a.lacks(stage); why != "" {
		return why, nil
	}
	before, _ := config.Before(stage)
	passes, err := p.repo.stagePasses(before)
	if err != nil {
		return "", err
	}
	decision, err := p.checkPromotion(ref, stage.Name, a.From, a.Commit, passes)
	if err != nil || decision.refused != "" {
		return decision.refused, err
	}
	_, now, err := p.repo.tag(stage.EnvironmentTag())
	if err != nil {
		return "", err
	}
	if now != a.From {
		return fmt.Sprintf("%s runs %s now, which isn't what it ran when this was asked for", stage.Name, short(now)), nil
	}
	return "", nil
}

func (p *promoter) collect(ctx context.Context, config *Config) error {
	if p.page == nil || !p.told && p.page.connected() && time.Since(p.collected) < catchUp {
		return nil
	}
	p.told = true // until this works
	asks, err := p.page.stageAsks(ctx)
	if err != nil {
		return err
	}
	for _, a := range asks {
		stage, err := config.Stage(a.Stage)
		if err != nil || a.Stage == "" || !stage.Deploys() {
			continue
		}
		_, last, err := p.asked(a.Stage)
		if err != nil {
			return err
		}
		if !a.Time.After(last.Time) {
			continue // it was collected before, or somebody asked for something else since
		}
		if _, err := p.ask(ctx, a.Stage, a.Ask); err != nil {
			return err
		}
	}
	p.told, p.collected = false, time.Now()
	return nil
}
