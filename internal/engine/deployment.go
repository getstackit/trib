package engine

import (
	"fmt"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
)

// A deployment has two sources of evidence. Only check the environment
// after the adapter reports success.
type deploymentObservation struct {
	adapter    string
	answer     adapter.DeployAnswer
	deployErr  error
	waited     time.Duration // at the adapter response, before checking the environment
	running    string
	runningErr error
}

// observed decides the next state without calling either service.
func (p Promotion) observed(o deploymentObservation, at time.Time) Promotion {
	if o.deployErr != nil {
		p.Why = o.deployErr.Error()
		if !p.Started && o.waited > silentLimit {
			p.unknown(p.Why, at)
		}
	} else {
		p.Jobs = o.answer.Jobs
		p.Started, p.URL, p.Why = true, o.answer.URL, o.answer.Why
		switch {
		case o.answer.State == adapter.Failed:
			p.end(PromotionStateFailed, p.Why, at)
		case o.answer.State == adapter.Deployed && o.runningErr != nil:
			p.Why = o.runningErr.Error()
		case o.answer.State == adapter.Deployed && o.running != p.Commit:
			p.Why = fmt.Sprintf("%s says it is there, but the environment says that it runs %s", o.adapter, short(o.running))
		case o.answer.State == adapter.Deployed:
			p.end(PromotionStateDone, p.Why, at)
		}
	}
	if p.Ended == nil && o.waited > deployLimit {
		p.unknown(strings.TrimSuffix(fmt.Sprintf("it took more than %s: %s", deployLimit, p.Why), ": "), at)
	}
	return p
}

// unknown keeps the failed state for existing readers. A fresh promotion
// can repeat an external effect, so only a person may start one now.
func (p *Promotion) unknown(why string, at time.Time) {
	p.Uncertain = true
	if p.Automatic {
		why += ". Check the deployment and promote by hand to resume automatic deployments"
	}
	p.end(PromotionStateFailed, why, at)
}

func (p *Promotion) end(state PromotionState, why string, at time.Time) {
	p.State, p.Why, p.Ended = state, why, &at
}
