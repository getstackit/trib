package engine

import (
	"encoding/json"
	"errors"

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
