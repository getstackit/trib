package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
)

// A stackLanding is what the queue needs from a prepared stack. The pull
// request that lands can be the top member or a separate pull request.
// The adapter's notes and recovery data stay with the submitting clone.
type stackLanding struct {
	Pull    adapter.StackMember
	Members []adapter.StackMember
}

func landingOf(plan adapter.StackPlan) *stackLanding {
	s := &stackLanding{Members: plan.Members}
	top := plan.Members[len(plan.Members)-1]
	if !plan.Combines {
		s.Pull = top
	} else if plan.Combined != nil && *plan.Combined != top {
		s.Pull = *plan.Combined
	}
	// A preview or a claim that the top itself is a new PR has no valid
	// landing pull. It must never fall back to landing the top.
	return s
}

func (s *stackLanding) separate() bool {
	return s != nil && s.Pull != s.Members[len(s.Members)-1]
}

// trailer keeps the existing Trib-Stack format for other clients and watchers.
func (s *stackLanding) trailer() (string, error) {
	plan := adapter.StackPlan{Members: s.Members}
	if s.separate() {
		if s.Pull.Commit == "" {
			return "", errors.New("the request doesn't name the combined pull request")
		}
		plan.Combines, plan.Combined = true, &s.Pull
	}
	data, err := json.Marshal(plan)
	return stackTrailer + ": " + string(data) + "\n", err
}

// A request can only use the approvals of the stack prepared for this tip.
func (q Request) matchesLanding() bool {
	if q.landing == nil {
		return !q.Combines
	}
	return q.Branch == q.landing.Pull.Branch && q.SHA == q.landing.Pull.Commit
}

// StackSummary is attached only when the pinned member PRs still match.
type StackSummary struct {
	Approval string      `json:"approval"` // pending, consolidated, or individual
	Members  []StackPull `json:"members"`
}

type StackPull struct {
	Branch   string `json:"branch"`
	SHA      string `json:"sha"`
	PR       int    `json:"pr"`
	Base     string `json:"base"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Approved bool   `json:"approved"`
}

// stackOf shows a stack only while the request and all its members match.
// Otherwise an independent review request could be hidden.
func (r Repo) stackOf(u *unlanded, head string, q Request, pulls *Pulls) (*StackSummary, error) {
	if q.landing == nil || !q.matchesLanding() {
		return nil, nil
	}
	var summary StackSummary
	if _, err := r.inspectStack(u, head, q, pulls, &summary); err != nil || len(summary.Members) == 0 {
		return nil, err
	}
	return &summary, nil
}

// inspectStack fills in a summary only after checking the whole stack. When
// the top lands, the ordinary branch approval checks still decide if it may.
func (r Repo) inspectStack(u *unlanded, head string, q Request, pulls *Pulls, summary *StackSummary) (*Verdict, error) {
	hold := func(reason Reason, pull int, why string) (*Verdict, error) {
		return &Verdict{Why: why, Reason: reason, Pull: pull}, nil
	}
	stack := q.landing
	separate := stack.separate()
	if pulls == nil || separate && pulls.Error != "" {
		return hold(ReasonPullUnknown, 0, "waiting for current pull requests for the stack")
	}
	all := stack.Members
	included := map[string]bool{}
	if separate {
		if err := r.checkCombined(stack, u.target, head); err != nil {
			return hold(ReasonStackChanged, 0, err.Error())
		}
		all = append(slices.Clone(all), stack.Pull)
	}
	var missing []string
	var members []StackPull
	combined := false
	for _, m := range all {
		open := pulls.Open[m.Branch]
		if u.tips[m.Branch] != m.Commit {
			return hold(ReasonStackChanged, 0, fmt.Sprintf("%s changed or landed after the stack was made ready", m.Branch))
		}
		if open.Number != m.Number {
			return hold(ReasonStackChanged, 0, fmt.Sprintf("waiting for matching pull request #%d on %s", m.Number, m.Branch))
		}
		var approved bool
		if separate {
			review, blocked := exactStackReview(m, open)
			approved = review != notReviewed
			if blocked != nil {
				return blocked, nil
			}
			included[m.Branch] = true
			if m == stack.Pull {
				combined = approved
				continue
			}
		} else {
			// Preparing the top can change the bases on the forge. Show the
			// original chain and use the same reviews as ordinary branches.
			pull, err := r.pull(pulls, m.Branch, m.Commit)
			if err != nil {
				return nil, err
			}
			approved = pull.State == "approved"
		}
		if summary != nil {
			members = append(members, StackPull{m.Branch, m.Commit, m.Number, m.Into, open.Title, open.URL, approved})
		}
		if !approved {
			missing = append(missing, fmt.Sprintf("#%d", m.Number))
		}
	}
	if separate {
		for name, open := range pulls.Open {
			if !included[name] && u.tips[name] != "" && u.has(q.SHA, name) {
				return hold(ReasonStackChanged, open.Number, fmt.Sprintf("pull request #%d is included but missing from the stack", open.Number))
			}
		}
	}
	if summary != nil {
		summary.Members = members
		switch {
		case combined:
			summary.Approval = "consolidated"
		case len(missing) == 0:
			summary.Approval = "individual"
		default:
			summary.Approval = "pending"
		}
	}
	if separate && !combined && len(missing) > 0 {
		n := stack.Pull.Number
		return hold(ReasonNeedsApproval, n, fmt.Sprintf("pull request #%d needs approval for the whole stack, or approve %s individually", n, strings.Join(missing, ", ")))
	}
	return nil, nil
}
