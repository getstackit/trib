package engine

import (
	"context"
	"time"
)

// automaticTries is how often trib deploys a commit by itself if that fails, since where things
// run has outages too.
const automaticTries = 3

// automaticWait is how long it leaves a failure alone. Tests set it.
var automaticWait = 5 * time.Minute

// Refused requests do not resolve an uncertain outcome. Older watchers
// left the interrupted step in Running when they recorded a failed rollout.
func (r PromotionReport) needsReview() bool {
	p := r.lastDeployment()
	return p != nil && p.State == PromotionStateFailed && (p.Uncertain || p.Rollout != nil && p.Rollout.Running != "")
}

// askItself promotes what passed the stage before, if the stage is automatic. That goes the way
// of any other promotion, so it is refused for the same reasons and shows in the same places.
func (p *promoter) askItself(ctx context.Context, config *Config, ref string, stage Stage) error {
	if !stage.Automatic {
		return nil
	}
	rep, err := p.repo.promotions(stage.Name)
	if err != nil || rep.active() != nil || rep.needsReview() {
		return err
	}
	// A request that nobody has answered, or a deployment under way, comes first. Otherwise a
	// busy branch would replace each one before it is done.
	if id, last, err := p.asked(stage.Name); err != nil || id != "" && rep.answer(id).Ended == nil && time.Since(last.Time) < AskFresh+deployLimit {
		return err
	}
	e, err := p.environmentSnapshot(ref, config, stage)
	if err != nil || e.Ready == "" || e.Refused != "" || rep.settled(e.Ready, e.Running, time.Now()) {
		return err
	}
	_, err = p.ask(ctx, stage.Name, Ask{Commit: e.Ready, From: e.Running, By: "trib", Time: time.Now(), Automatic: true})
	return err
}

// settled says whether trib leaves it at what became of a commit, rather than asking by itself.
// If a person went back from it, it stays that way until a newer commit is ready.
func (r PromotionReport) settled(commit, running string, now time.Time) bool {
	failed := 0
	for _, o := range r.Past {
		if o.Commit != commit {
			continue
		}
		switch {
		case !r.Past[0].Automatic, o.Ended == nil, o.State == PromotionStateDone:
			return true
		case o.State == PromotionStateRefused && o.From == running:
			return true
		case o.State == PromotionStateFailed:
			failed++
			if now.Sub(*o.Ended) < automaticWait {
				return true
			}
		}
	}
	return failed >= automaticTries
}
