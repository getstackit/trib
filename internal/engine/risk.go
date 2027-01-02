package engine

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/config"
)

const (
	// riskTimeout is how long the hook for risk may take.
	riskTimeout = 2 * time.Minute
	// riskGrace is how long work waits for its answer before it is tested without one.
	riskGrace = 10 * time.Second
	// riskRetry is how long trib leaves the hook alone after it failed.
	riskRetry = 5 * time.Minute
	// riskRetryRequired is that if nothing can land without its answer.
	riskRetryRequired = 30 * time.Second
	// risksAtOnce is how much work it is asked about in one go.
	risksAtOnce = 100
)

// Risk is what a project's own hook makes of some work.
type Risk struct {
	ForHead string `json:"for_head,omitempty"`
	Level   string `json:"level"`
	Reason  string `json:"reason,omitempty"`
	Alone   bool   `json:"alone,omitempty"` // it is tested by itself
	// Told is what the hook heard about reviews, so that it is asked again once that changes.
	Told string `json:"told,omitempty"`
	Hook string `json:"hook,omitempty"` // the one that said so
	// Approval is why the work is held, until the hook leaves this out.
	Approval string `json:"approval,omitempty"`
	// PageReview allows a writer to satisfy this hold on the page for this exact submission.
	PageReview bool `json:"page_review,omitempty"`
	// ApprovalFiles are exact paths to show first while Approval holds this change.
	ApprovalFiles []string `json:"approval_files,omitempty"`
	// Checks are what the work has to pass besides the usual checks.
	Checks []string `json:"checks,omitempty"`
}

// reviewed is what the hook hears about the pull requests of some work.
type reviewed struct {
	pulls  []LandedPull
	review string // empty if trib doesn't know
	tip    string // only reviews of the submitted tip
}

func (v reviewed) String() string {
	parts := []string{v.review, v.tip}
	for _, p := range v.pulls {
		parts = append(parts, fmt.Sprintf("#%d %s", p.Number, strings.Join(p.Approved, ",")))
	}
	return strings.Join(parts, " ")
}

// changed says whether the hook should hear of that after what it was told before. While the
// forge doesn't answer there is nothing new to say.
func (v reviewed) changed(told string) bool { return v.review != "" && v.String() != told }

// reviewed says that about all of the work that a request would land.
func (l *lander) reviewed(u *unlanded, q Request) (reviewed, error) {
	p := l.report.Pulls
	if p == nil || p.Error != "" && !l.pullsKnown[q.id()] {
		return reviewed{}, nil
	}
	return l.repo.reviewed(p, u, q)
}

func independentReviewer(author, reviewer string) bool {
	return author != "" && reviewer != "" && !strings.EqualFold(author, reviewer)
}

// combinedReview describes the strongest approval covering the whole change.
// The landing gate separately verifies the prepared merge and all branch tips.
func (s *stackLanding) combinedReview(p *Pulls) string {
	combined, blocked := exactStackReview(s.Pull, p.Open[s.Pull.Branch])
	if blocked != nil {
		return notReviewed
	}
	allApproved, allIndependent := true, true
	for _, m := range s.Members {
		review, blocked := exactStackReview(m, p.Open[m.Branch])
		if blocked != nil {
			return notReviewed
		}
		allApproved = allApproved && review != notReviewed
		allIndependent = allIndependent && review == reviewedByOthers
	}
	switch {
	case combined == reviewedByOthers || allIndependent:
		return reviewedByOthers
	case combined == reviewedByAuthor || allApproved:
		return reviewedByAuthor
	default:
		return notReviewed
	}
}

func (r Repo) reviewed(p *Pulls, u *unlanded, q Request) (reviewed, error) {
	reach := u.reach(q.SHA)
	pulls, err := r.landedPulls(p, func(sha string) bool { return reach[sha] })
	if err != nil {
		return reviewed{}, err
	}
	if q.landing.separate() && q.matchesLanding() {
		return reviewed{pulls: pulls, review: reviewOf(pulls), tip: q.landing.combinedReview(p)}, nil
	}
	atTip := map[int]bool{}
	for branch, pr := range p.Open {
		if p.Seen[branch].Commit == q.SHA {
			atTip[pr.Number] = true
		}
	}
	tip := notReviewed
	for _, pull := range pulls {
		if !atTip[pull.Number] || len(pull.Approved) == 0 {
			continue
		}
		// With no author, we can confirm approval but not independence.
		if !slices.ContainsFunc(pull.Approved, func(by string) bool {
			return independentReviewer(pull.By, by)
		}) {
			tip = reviewedByAuthor
			break
		}
		tip = reviewedByOthers
	}
	return reviewed{pulls: pulls, review: reviewOf(pulls), tip: tip}, nil
}

func (r Repo) riskRequest(branch, head string) adapter.RiskRequest {
	return adapter.RiskRequest{Version: adapter.Version, Event: config.RiskHook, Repo: path.Base(r.Dir), Branch: branch, Head: head}
}

// riskWork is what the hook hears about some work.
func riskWork(u *unlanded, q Request, v reviewed, files []string) adapter.RiskWork {
	w := adapter.RiskWork{Commit: q.SHA, Branch: q.Branch, Title: q.Title, Author: q.Author, Files: append([]string{}, files...), Review: v.review, TipReview: v.tip}
	by := madeBy(u.own(q.SHA, ""), q.handedBy).or(q.Author)
	w.Person, w.Queued = by.Person, q.queuedBy()
	for _, a := range by.Agents {
		if !slices.Contains(w.Agents, a.Name) {
			w.Agents = append(w.Agents, a.Name)
		}
	}
	for _, p := range v.pulls {
		w.Pulls = append(w.Pulls, adapter.RiskPull(p))
	}
	return w
}

// riskSaid is what trib keeps of the answer of a hook that was told that of reviews.
func riskSaid(w adapter.Risk, hook, told string) Risk {
	return Risk{ForHead: w.ForHead, Level: oneLine(w.Level, 40), Reason: oneLine(w.Reason, 300), Alone: w.Alone || len(w.Checks) > 0, Checks: w.Checks, Told: told, Hook: hook, Approval: oneLine(w.Approval, 300), PageReview: w.PageReview, ApprovalFiles: w.ApprovalFiles}
}

func (r Risk) applies(hook, head string) bool {
	return r.Hook == hook && (r.ForHead == "" || r.ForHead == head)
}

// holds says why work with that answer can't land on a branch, or nothing if it can.
func (r Risk) holds(settings *Config, branch string) (why string, reason Reason) {
	for _, name := range r.Checks {
		if _, known := settings.Checks[name]; !known {
			return fmt.Sprintf("the risk hook asks for the check %q, which trib.yaml on %s doesn't have", name, branch), ReasonRiskUnknown
		}
	}
	if r.Approval != "" {
		return "the risk hook holds it: " + r.Approval, ReasonNeedsApproval
	}
	return "", ""
}

// risks asks the project's hook for risk about work in line, once for each
// commit, and again when its reviews changed.
// trib doesn't judge the answer. It only waits for it for a moment, unless it is required.
type risks struct {
	hook    string // the hook that owns this state
	done    bell   // rings when there is an answer
	began   time.Time
	about   map[string]string    // the commits that it is being asked about, with what it is told of reviews
	found   chan riskAnswer      // where that answer comes
	stop    func()               // gives up on it
	again   time.Time            // when to ask next, after it failed
	mute    map[string]muted     // commits that it said nothing about
	said    string               // the last problem, so that it is only mentioned once
	asked   map[string]time.Time // when it was last asked about each commit
	unasked map[string]bool      // work without an answer
	must    bool                 // nothing lands without its answer
}

// muted is which hook had nothing to say, and what it was told of reviews.
type muted struct{ hook, told string }

type riskAnswer struct {
	adapter.RiskAnswer
	err error
}

// gate holds work back as long as the project's hook asks for an approval, or has yet to answer
// if it has to. trib doesn't judge who approved: the hook hears that, and says when it is enough.
// Hotfixes have rules of their own, and what trib puts back or reverts by itself needs none.
func (l *lander) gate(u *unlanded, settings *Config, head string, q Request) (*Verdict, error) {
	hook := settings.Hooks[config.RiskHook]
	if hook.Use == "" || !l.usesRisk(q) {
		return nil, nil
	}
	k, ok := l.report.Risks[q.SHA]
	ok = ok && k.applies(hook.Use, head)
	if hook.Required {
		v, err := l.reviewed(u, q)
		if err != nil {
			return nil, err
		}
		if !ok || v.changed(k.Told) {
			why := fmt.Sprintf("trib-hook-%s has yet to say what this needs", hook.Use)
			if m, mute := l.risk.mute[q.SHA]; mute && m.hook == hook.Use {
				why = fmt.Sprintf("trib-hook-%s said nothing about this, and work needs its answer here", hook.Use)
			} else if l.risk.said != "" {
				why += ": " + l.risk.said
			}
			return &Verdict{Why: why, Reason: ReasonRiskUnknown}, nil
		}
	}
	if !ok {
		return nil, nil
	}
	why, reason := k.holds(settings, l.branch)
	if why == "" {
		return nil, nil
	}
	if reason == ReasonNeedsApproval && k.PageReview {
		if l.pageReviewer(head, q) != "" {
			return nil, nil
		}
	} else if p := l.report.Pulls; reason == ReasonNeedsApproval && p != nil && !p.has(q.work()) {
		reason = ReasonNeedsPull
	}
	return &Verdict{Why: why, Reason: reason}, nil
}

// asks returns the checks that the project's hook wants for some work.
func (l *lander) asks(work []Request) (names []string) {
	for _, q := range work {
		for _, name := range l.report.Risks[q.SHA].Checks {
			if l.usesRisk(q) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// askRisk takes in what the hook said, and asks it about what is new in line.
func (l *lander) askRisk(ctx context.Context, u *unlanded, head string, requests []Request) error {
	var hook config.Hook
	if c, err := l.repo.config(head); err == nil {
		hook = c.Hooks[config.RiskHook]
	}
	r := &l.risk
	if r.hook != hook.Use {
		r.drop()
		*r = risks{hook: hook.Use, done: r.done}
	}
	r.must = hook.Required
	name := r.hook
	if name == "" {
		l.report.Risks = nil
		return nil
	}
	program := "trib-hook-" + name
	known := map[string]Risk{}
	for _, q := range requests {
		if v, ok := l.report.Risks[q.SHA]; ok && v.applies(name, head) {
			known[q.SHA] = v
		}
	}
	maps.DeleteFunc(r.mute, func(sha string, by muted) bool { return by.hook != name || !contains(requests, sha) })
	maps.DeleteFunc(r.asked, func(sha string, _ time.Time) bool { return !contains(requests, sha) })
	select {
	case a := <-r.found:
		problem := ""
		if a.err != nil {
			problem = a.err.Error()
			r.again = time.Now().Add(riskRetry)
			if r.must {
				r.again = time.Now().Add(riskRetryRequired)
			}
		} else {
			answered := map[string]bool{}
			for _, w := range a.Work {
				if told, ok := r.about[w.Commit]; ok && contains(requests, w.Commit) {
					answered[w.Commit] = true
					if w.ForHead != "" && w.ForHead != head {
						continue // the target moved while the hook was running
					}
					known[w.Commit] = riskSaid(w, name, told)
					delete(r.mute, w.Commit)
				}
			}
			for sha, told := range r.about {
				if !answered[sha] {
					delete(known, sha)
					r.mute[sha] = muted{name, told}
				}
			}
		}
		if problem != "" && problem != r.said && ctx.Err() == nil {
			fmt.Fprintf(l.out, "can't tell how risky work is, so %s: %s\n", map[bool]string{true: "it waits", false: "it is tested as usual"}[r.must], problem)
		}
		r.said = problem
		r.drop()
	default:
	}
	l.report.Risks = known
	// Work that came while it was thinking about other work gets its turn too.
	r.unasked = map[string]bool{}
	for _, q := range requests {
		_, answered := known[q.SHA]
		_, mute := r.mute[q.SHA]
		r.unasked[q.SHA] = !answered && !mute && l.usesRisk(q)
	}
	if r.found != nil || time.Now().Before(r.again) {
		return nil
	}
	var ask []Request
	reviews := map[string]reviewed{}
	for _, q := range requests {
		if !l.usesRisk(q) || !l.report.wants(q) || len(ask) == risksAtOnce {
			continue
		}
		v, err := l.reviewed(u, q)
		if err != nil {
			return err
		}
		k, ok := known[q.SHA]
		m, mute := r.mute[q.SHA]
		if told := k.Told + m.told; !ok && !mute || v.changed(told) || (k.Approval != "" || mute && r.must) && time.Since(r.asked[q.SHA]) >= riskRetry {
			ask, reviews[q.SHA] = append(ask, q), v
		}
	}
	if len(ask) == 0 {
		return nil
	}
	files, err := l.repo.changes(head, ask)
	if err != nil {
		return nil // whoever needs that says so
	}
	in := l.repo.riskRequest(l.branch, head)
	r.about = map[string]string{}
	if r.asked == nil {
		r.asked = map[string]time.Time{}
	}
	for _, q := range ask {
		v := reviews[q.SHA]
		in.Work = append(in.Work, riskWork(u, q, v, files[q.SHA]))
		r.about[q.SHA], r.asked[q.SHA] = "", time.Now()
		if v.review != "" {
			r.about[q.SHA] = v.String()
		}
	}
	if r.done == nil {
		r.done = make(bell, 1)
	}
	if r.mute == nil {
		r.mute = map[string]muted{}
	}
	ctx, r.stop = context.WithCancel(l.lasting(ctx))
	found, done, repo := make(chan riskAnswer, 1), r.done, l.repo
	r.began, r.found = time.Now(), found
	go func() {
		var a riskAnswer
		a.err = repo.askSlowly(ctx, riskTimeout, program, in, &a.RiskAnswer)
		found <- a
		done.ring()
	}()
	return nil
}

// queuedBy says whether an agent or a person handed the work over, or nothing if trib did.
func (q Request) queuedBy() string {
	switch {
	case q.autoPull != 0:
		return ""
	case len(q.handedBy.Agents) > 0:
		return "agent"
	}
	return "person"
}

// wants says whether trib still means to test some work.
func (r *QueueReport) wants(q Request) bool { return verdict(r.Returned, q.id()) == nil }

func (r *risks) drop() {
	if r.stop != nil {
		r.stop()
	}
	r.about, r.found, r.stop = nil, nil, nil
}

// pending says whether some work should wait a little, because its answer may come soon. If work
// needs that, it waits for as long as it takes.
func (r *risks) pending(q Request) bool {
	_, asked := r.about[q.SHA]
	return (asked || r.unasked[q.SHA]) && r.found != nil && (r.must || time.Since(r.began) < riskGrace)
}

func (r Risk) String() string {
	s := "risk: " + r.Level
	if r.Reason != "" {
		s += ", " + r.Reason
	}
	if len(r.Checks) > 0 {
		s += ", has to pass " + strings.Join(r.Checks, ", ") + " too"
	}
	if r.Alone {
		s += " (tested by itself)"
	}
	return s
}

// apart leaves work that is to be tested by itself out of a batch, or returns only that
// if it comes first.
func (r *QueueReport) apart(work []Request) []Request {
	if len(work) < 2 {
		return work
	}
	if r.Risks[work[0].SHA].Alone {
		return work[:1]
	}
	return slices.DeleteFunc(slices.Clone(work), func(q Request) bool { return r.Risks[q.SHA].Alone })
}

// oneLine makes text from outside fit for a line of a report.
func oneLine(s string, most int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > most {
		return string(r[:most]) + "…"
	}
	return s
}
