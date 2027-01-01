package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/getstackit/trib/internal/git"
)

// push moves the branch on from head to a commit that follows it, unless someone else
// moved it first. The report that this ends the checking goes along with it.
func (l *lander) push(ctx context.Context, head, commit string, work ...Request) (moved bool, err error) {
	if ok, err := l.recheck(ctx, head, work); !ok || err != nil {
		return !ok, err
	}
	var on *PromotionReport // what a hotfix relies on
	if l.hotfix != "" {
		if on, err = l.standsOn(ctx, head); on == nil || err != nil {
			return err == nil, err
		}
	}
	after := l.report.afterLanding(work)
	if after.Isolation != nil && (after.Isolation.Broken || after.Isolation.Base != head) {
		after.Isolation = nil
	} else if after.Isolation != nil {
		// The next watcher filters out the handovers removed by this push.
		plan := *after.Isolation
		plan.Base = commit
		after.Isolation = &plan
	}
	data, err := json.Marshal(after)
	if err != nil {
		return false, err
	}
	deletes, changed, err := l.guardRequests(ctx, work)
	if changed || err != nil {
		return changed, err
	}
	// The work can have commits that someone pushed to the branch meanwhile. Git would take
	// that for a fast-forward, but then the branch's first parents would pass those by.
	old := head
	var also []Event
	if on != nil {
		if old, err = l.repo.ref(l.repo.at(l.branch)); err != nil {
			return false, err
		}
		// No promotion can be accepted between that check and this push.
		on.Hotfix = commit
		claim, err := json.Marshal(on)
		if err != nil {
			return false, err
		}
		also = append(also, promotionEvent(l.hotfix, claim, &reportLease{old: on.revision}))
	}
	tx := git.Transaction{git.Update(git.Branch(l.branch), old, commit)}
	report := string(data)
	if err := l.share(ctx, report, append(tx, deletes...), !landsOnly(work), also...); err != nil {
		moved, err := l.recoverPush(ctx, head, commit, report, err)
		if err != nil && on != nil {
			// The report was fetched again by now. If it changed, the hotfix has another go.
			if now, readErr := l.repo.promotions(l.hotfix); readErr == nil && now.revision != on.revision {
				return true, nil
			}
		}
		if moved || err != nil {
			return moved, err
		}
	}
	l.report.First = l.report.firstWithout(work)
	return false, nil
}

// landsOnly says whether a push does no more than land what others handed over. An older trib
// watch may still finish that after a newer one took over. What it does about a broken branch
// only makes sense along with its report.
func landsOnly(work []Request) bool {
	return len(work) > 0 && !slices.ContainsFunc(work, Request.generated)
}

// afterLanding builds the report to publish atomically with a landing.
// An overtaking push leaves the active batch intact. Match the handover
// because a retry can submit the same commit under a new request ID.
func (r QueueReport) afterLanding(work []Request) QueueReport {
	if r.ActiveBatch != nil && slices.ContainsFunc(work, func(q Request) bool { return q.id() == r.Checking.Request }) {
		r.ActiveBatch = nil
	}
	r.Error = ""
	r.First = r.firstWithout(work)
	return r
}

// recoverPush distinguishes a rejected push, a lost reply and a concurrent
// update. The remote may already have advanced beyond our landing.
func (l *lander) recoverPush(ctx context.Context, head, commit, report string, pushErr error) (moved bool, err error) {
	if err := l.repo.fetch(ctx, l.branch); err != nil {
		return false, errors.Join(pushErr, err)
	}
	now, err := l.repo.newest(l.branch)
	if err != nil {
		return false, err
	}
	if now == head {
		return false, pushErr // the branch didn't move, so that isn't the reason
	}
	if on, err := l.repo.contains(now, commit); err != nil {
		return false, err
	} else if on {
		l.published = report
		return false, nil // it got there, and only the answer was lost
	}
	fmt.Fprintf(l.out, "%s moved in the meantime, trying again\n", l.branch)
	return true, nil
}
