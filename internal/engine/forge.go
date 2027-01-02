package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	cfg "github.com/getstackit/trib/internal/config"
)

// ForgeSource says where trib learned about pull requests, if a project uses them.
type ForgeSource struct {
	From  string `json:"from"`            // the adapter's name in trib.yaml
	Error string `json:"error,omitempty"` // why there is no newer answer from it
	// CommitURL is where people see a commit there, with adapter.CommitMark for its hash.
	CommitURL string `json:"commit_url,omitempty"`
	// NewPullURL opens the forge's form with {branch} in the path and {title} in the query.
	NewPullURL string `json:"new_pull_url,omitempty"`
}

// Pulls is what the machine landing work last heard from the adapter for the forge.
type Pulls struct {
	ForgeSource
	Open map[string]adapter.Pull `json:"open,omitempty"` // by branch
	Seen map[string]seenWork     `json:"seen,omitempty"` // what is on those branches
	// Closed has the last one of branches that have no open one and still have its commits.
	Closed map[string]adapter.Pull `json:"closed,omitempty"`
}

// seenWork is what is on a branch, and since when trib knows that.
type seenWork struct {
	Commit    string    `json:"commit"`
	Since     time.Time `json:"since"` // reviews can carry over a handoff with the same tree
	HeadSince time.Time `json:"head_since,omitzero"`
}

// Pull is the pull request of a branch, and what trib makes of its reviews.
type Pull struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Into   string `json:"into"`
	// Stacked says that the forge has it in a stack, and so doesn't let its base change.
	Stacked bool `json:"stacked,omitempty"`
	// State is one of:
	//   draft     whoever made it isn't done
	//   review    nobody has approved it
	//   changed   someone did, but there are newer commits
	//   refused   someone asked for changes
	//   approved  a person approved these commits
	//   merged    it is closed, and so was merged into something
	//   closed    it is closed for another reason
	State string     `json:"state"`
	By    []string   `json:"by,omitempty"`    // who said so
	Ended *time.Time `json:"ended,omitempty"` // when it was closed
}

// asking is when an adapter last had to answer, and the requests there were then.
type asking struct {
	at    time.Time
	about map[RequestID]bool
}

// due says whether to ask again: the last answer is old, or it doesn't cover some work.
func (a *asking) due(requests []Request, after time.Duration) bool {
	return time.Since(a.at) >= after || slices.ContainsFunc(requests, func(q Request) bool { return !a.about[q.id()] })
}

func (a *asking) asked(requests []Request) {
	a.at, a.about = time.Now(), map[RequestID]bool{}
	for _, q := range requests {
		a.about[q.id()] = true
	}
}

// learnPulls asks the project's forge which pull requests are open. If that fails, trib
// goes by the last answer. That can't be right for newer work, so that is held.
func (l *lander) learnPulls(ctx context.Context, config *Config, u *unlanded, requests []Request) error {
	name := config.Adapters.Forge
	if name == "" {
		l.report.Pulls = nil
		return nil
	}
	was, now := l.report.Pulls, time.Now()
	if err := l.see(u, now); err != nil {
		return err
	}
	if was != nil && was.From != name {
		was, l.pullsKnown = nil, nil
	}
	if was == nil || l.askPulls.due(requests, l.page.askAfter()) {
		p := &Pulls{From: name}
		if was != nil {
			p.CommitURL = was.CommitURL // it isn't asked while nothing is on its way
		}
		var answer adapter.PullsAnswer
		var err error
		if len(u.tips) > 0 {
			branches := u.branches()
			observed := make(map[string]adapter.ObservedHead, len(branches))
			for _, branch := range branches {
				s := l.seen[branch]
				observed[branch] = adapter.ObservedHead{Commit: s.Commit, Since: s.HeadSince}
			}
			err = l.repo.askAdapter(ctx, "trib-forge-"+name, adapter.PullsRequest{Version: adapter.Version, Ask: "pulls",
				Remote: remoteName, Target: l.branch, Branches: branches, ObservedAt: now, Observed: observed}, &answer)
		}
		if ctx.Err() != nil {
			return nil
		}
		l.askPulls.asked(requests)
		if err != nil {
			p.Error = err.Error()
			if was != nil {
				p.Open, p.Closed = was.Open, was.Closed
			}
			if was == nil || was.Error != p.Error {
				fmt.Fprintf(l.out, "can't ask %s about pull requests: %v\n", name, err)
			}
		} else {
			l.pullsKnown = l.askPulls.about
			p.NewPullURL = answer.NewPullURL
			if answer.CommitURL != "" {
				p.CommitURL = answer.CommitURL
			}
			for _, a := range answer.Pulls {
				if _, ok := u.tips[a.Branch]; ok {
					if p.Open == nil {
						p.Open = map[string]adapter.Pull{}
					}
					var early bool
					if a.Reviews, early = l.seen[a.Branch].settle(a.Reviews, now); early {
						l.askPulls.at = time.Time{}
					}
					p.Open[a.Branch] = a
				}
			}
			for _, a := range answer.Closed {
				if !u.reach(u.tips[a.Branch])[a.Head] {
					continue // it has landed, or the branch is about something else now
				}
				if p.Closed == nil {
					p.Closed = map[string]adapter.Pull{}
				}
				p.Closed[a.Branch] = a
			}
		}
		l.report.Pulls = p
	}
	l.report.Pulls.Seen = nil
	for branch := range l.report.Pulls.Open {
		if s, ok := l.seen[branch]; ok {
			if l.report.Pulls.Seen == nil {
				l.report.Pulls.Seen = map[string]seenWork{}
			}
			l.report.Pulls.Seen[branch] = s
		}
	}
	if config.Adapters.Stacks == "" {
		// What a pull request goes into is what it is stacked on.
		p := l.report.Pulls
		l.report.Stacks = &Stacks{From: p.From, On: map[string]string{}}
		for branch, pull := range p.Open {
			l.report.Stacks.On[branch] = pull.Into
		}
	}
	return nil
}

// see notes what is on each branch. Handing work over doesn't make it other work.
func (l *lander) see(u *unlanded, now time.Time) error {
	if l.seen == nil && l.report.Pulls != nil {
		l.seen = l.report.Pulls.Seen // from an earlier process
	}
	seen := map[string]seenWork{}
	for branch, tip := range u.tips {
		s, ok := l.seen[branch]
		if s.Commit != tip || s.HeadSince.IsZero() {
			s.HeadSince = now
		}
		if ok && s.Commit != tip {
			same, err := l.repo.sameWork(tip)
			if err != nil {
				return err
			}
			ok = slices.Contains(same, s.Commit)
		}
		if !ok {
			s.Since = now
		}
		s.Commit = tip
		seen[branch] = s
	}
	l.seen = seen
	return nil
}

// settle finds out what people looked at who only left a time: what is on the branch, if
// that was there before. Otherwise they may have looked at something older, which doesn't
// count. If they said it after trib looked at the branch, there may be newer work that
// trib hasn't seen, so that is left out for now.
func (s seenWork) settle(reviews []adapter.Review, looked time.Time) (settled []adapter.Review, early bool) {
	for _, r := range reviews {
		if r.Commit == "" && r.Time.After(looked) {
			early = true
			continue
		}
		if r.Commit == "" && !r.Time.Before(s.Since) {
			r.Commit = s.Commit
		}
		settled = append(settled, r)
	}
	return settled, early
}

// pull says how the pull request of a branch is doing, or returns nil if it has none.
func (r Repo) pull(p *Pulls, branch, commit string) (*Pull, error) {
	if p == nil {
		return nil, nil
	}
	open, ok := p.Open[branch]
	if !ok {
		return nil, nil
	}
	found := &Pull{Number: open.Number, Title: open.Title, URL: open.URL, Into: open.Into, Stacked: open.Stacked, State: "review"}
	by := map[string][]string{}
	var same []string
	for _, v := range open.Reviews {
		switch v.Says {
		case adapter.Changes:
			by["refused"] = append(by["refused"], v.By)
		case adapter.Approved:
			if same == nil {
				var err error
				if same, err = r.sameWork(commit); err != nil {
					return nil, err
				}
			}
			state := "changed"
			if slices.Contains(same, v.Commit) {
				state = "approved"
			}
			by[state] = append(by[state], v.By)
		}
	}
	for _, state := range []string{"refused", "approved", "changed"} {
		if len(by[state]) > 0 {
			found.State, found.By = state, by[state]
			break
		}
	}
	if open.Draft {
		found.State, found.By = "draft", nil
	}
	return found, nil
}

// closed says how the pull request of a branch ended if nobody has gone on with the work
// since, or returns nil.
func (r Repo) closed(p *Pulls, branch, commit string) (*Pull, error) {
	if p == nil {
		return nil, nil
	}
	last, ok := p.Closed[branch]
	if !ok {
		return nil, nil
	}
	same, err := r.sameWork(commit)
	if err != nil || !slices.Contains(same, last.Head) {
		return nil, err
	}
	found := &Pull{Number: last.Number, Title: last.Title, URL: last.URL, Into: last.Into, State: "closed", Ended: &last.Ended}
	if last.Merged {
		found.State = "merged"
	}
	return found, nil
}

// over says that a pull request is closed, one way or another.
func (p *Pull) over() bool { return p != nil && p.Ended != nil }

// sameWork returns a commit and those that differ from it only by having been handed
// over. An approval of one is an approval of all. A commit that changes files doesn't
// count, even if it says that it hands something over.
func (r Repo) sameWork(commit string) ([]string, error) {
	out, err := r.git("log", "--first-parent", "--max-count=20", "--format=%H %T %P", commit)
	if err != nil {
		return nil, err
	}
	var same []string
	tree, parents := "", 1
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		if tree != "" && (f[1] != tree || parents != 1) {
			break
		}
		same, tree, parents = append(same, f[0]), f[1], len(f)-2
	}
	return same, nil
}

func (p *Pull) String() string { return fmt.Sprintf("pull request #%d", p.Number) }

// ApprovalReason says what keeps a pull request from landing, or nothing if a person approved it.
func (p *Pull) ApprovalReason() string {
	who := strings.Join(p.By, " and ")
	switch p.State {
	case "approved":
		return ""
	case "draft":
		return fmt.Sprintf("%s is still a draft: %s", p, p.URL)
	case "refused":
		return fmt.Sprintf("%s asked for changes in %s: %s", who, p, p.URL)
	case "changed":
		return fmt.Sprintf("%s has changed since %s approved it, so it needs another approval: %s", p, who, p.URL)
	}
	return fmt.Sprintf("%s needs a person's approval: %s", p, p.URL)
}

// approval says what is missing before some work may land, if it needs an approval.
// Opening a pull request asks for one, and a project can require one for changes to
// some files. It covers everything that the work would land, branches below it too.
func (l *lander) approval(u *unlanded, config *Config, head string, q Request) (*Verdict, error) {
	if v, err := l.pullApproval(u, config, head, q); v != nil || err != nil {
		return v, err
	}
	return l.gate(u, config, head, q)
}

func (l *lander) pullApproval(u *unlanded, config *Config, head string, q Request) (*Verdict, error) {
	if !q.matchesLanding() {
		return &Verdict{Reason: ReasonStackChanged, Why: "the queued branch or commit doesn't match the prepared stack"}, nil
	}
	if q.consolidated() {
		return l.stackApproval(u, head, q)
	}
	p := l.report.Pulls
	if q.autoPull != 0 && !l.selected(q) {
		return &Verdict{Why: fmt.Sprintf("pull request #%d is no longer selected at this commit or the forge did not answer", q.autoPull), Reason: ReasonPullUnknown, Pull: q.autoPull}, nil
	}
	if p == nil {
		return nil, nil
	}
	if p.Error != "" && !l.pullsKnown[q.id()] {
		return &Verdict{Why: fmt.Sprintf("it isn't known whether this has a pull request, because trib can't ask %s: %s", p.From, p.Error), Reason: ReasonPullUnknown}, nil
	}
	if q.Of != "" && p.has(q.Of) {
		open := p.Open[q.Of]
		return &Verdict{Why: fmt.Sprintf("%s has newer commits, and pull request #%d is about those too. Run trib land on %s again: %s", q.Of, open.Number, q.Of, open.URL), Reason: ReasonNewerCommits}, nil
	}
	seen := map[string]bool{}
	var missing func(branch, commit string) (*Verdict, error)
	missing = func(branch, commit string) (*Verdict, error) {
		if seen[branch] {
			return nil, nil
		}
		seen[branch] = true
		about := ""
		if branch != q.Branch {
			about = "it includes " + branch + ", and "
		}
		pull, err := l.repo.pull(p, branch, commit)
		if err != nil {
			return nil, err
		}
		if pull != nil {
			local := branch == q.Branch && pull.State == "review" && len(config.Approval) == 0 &&
				l.report.Risks[q.SHA].applies(config.Hooks["risk"].Use, head) && l.pageReviewer(head, q) != ""
			if why := pull.ApprovalReason(); why != "" && !local {
				return &Verdict{Why: about + why, Reason: pull.reason(), Pull: pull.Number, Refused: pull.State == "refused"}, nil
			}
		}
		// The rest may be what other pull requests are about.
		var below []string
		for _, name := range slices.Sorted(maps.Keys(p.Open)) {
			if _, ok := u.tips[name]; ok && name != branch && u.has(commit, name) {
				if v, err := missing(name, u.tips[name]); v != nil || err != nil {
					return v, err
				}
				below = append(below, u.finished(name))
			}
		}
		if pull != nil {
			if pull.Into == l.branch || l.hotfix != "" {
				return nil, nil
			}
			if _, ok := u.tips[pull.Into]; ok {
				// Whoever approved it saw only what comes after that branch.
				if v, err := missing(pull.Into, u.finished(pull.Into)); v != nil || err != nil {
					return v, err
				}
			}
			if pull.Stacked {
				return &Verdict{Why: fmt.Sprintf("%s%s goes into %s, and the forge doesn't let that change while it is in a stack. Land the whole stack with trib land --stack from the top of it, or take it out of the stack and change its base to %s: %s",
					about, pull, pull.Into, l.branch, pull.URL), Reason: ReasonPullBase, Pull: pull.Number}, nil
			}
			// GitHub calls a pull request merged if its base gets its commits, and
			// afterwards it is too late to change the base.
			return &Verdict{Why: fmt.Sprintf("%s%s goes into %s. Change its base to %s, or it would stay open after this lands: %s",
				about, pull, pull.Into, l.branch, pull.URL), Reason: ReasonPullBase, Pull: pull.Number}, nil
		}
		// Somebody who closes a pull request doesn't want the work, unless it is in another one.
		for _, name := range slices.Sorted(maps.Keys(p.Closed)) {
			last := p.Closed[name]
			if last.Merged || !u.reach(commit)[last.Head] || slices.ContainsFunc(below, func(b string) bool { return u.reach(b)[last.Head] }) {
				continue
			}
			if name != branch {
				about = "it includes " + name + ", and "
			}
			return &Verdict{Why: fmt.Sprintf("%spull request #%d was closed without merging. Reopen it or open another one to land this: %s", about, last.Number, last.URL), Reason: ReasonPullClosed, Pull: last.Number, Refused: true}, nil
		}
		file, err := l.repo.guarded(config, l.branch, head, commit, below)
		if err != nil || file == "" {
			return nil, err
		}
		return &Verdict{Why: fmt.Sprintf("%sit changes %s, which needs a person's approval here. Open a pull request for %s", about, file, u.branchOf(branch)), Reason: ReasonNeedsPull}, nil
	}
	return missing(q.Branch, q.SHA)
}

// guarded returns a file that some work changes and that takes an approval to change, if
// there is one. It leaves out what the approved branches below the work do.
func (r Repo) guarded(config *Config, branch, head, work string, below []string) (string, error) {
	if len(config.Approval) == 0 {
		return "", nil
	}
	with := head
	for _, b := range below {
		tree, err := r.merge(with, b, branch)
		if isMergeConflict(err) {
			with = head
			break
		}
		if err != nil {
			return "", err
		}
		with, err = r.commitTree(context.Background(), "trib: what was approved\n", string(tree), with, b)
		if err != nil {
			return "", err
		}
	}
	span := []string{with}
	if tree, err := r.merge(head, work, branch); isMergeConflict(err) {
		span[0] = head + "..." + work // it conflicts for now, so this is the best there is
	} else if err != nil {
		return "", err
	} else {
		span = append(span, string(tree))
	}
	specs := pathspecs(config.Approval)
	if !slices.ContainsFunc(config.Approval, func(p string) bool { return !strings.HasPrefix(p, "!") }) {
		specs = append(specs, ":(top)")
	}
	// Otherwise work could land without an approval by first changing what needs one.
	for _, specs := range [][]string{specs, {":(top)" + cfg.File}} {
		args := append([]string{"diff", "--name-only", "--no-renames", "--no-ext-diff", "-z"}, span...)
		out, err := r.git(append(append(args, "--"), specs...)...)
		if err != nil {
			return "", err
		}
		if file, _, _ := strings.Cut(out, "\x00"); file != "" {
			return file, nil
		}
	}
	return "", nil
}
