package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
)

// checkCombined makes sure that a pull request with a whole stack in it is only that: a clean
// merge of the top member into a commit of the target, where each member has the work of the
// one below. What the request says about it is only a claim.
func (r Repo) checkCombined(stack *stackLanding, target, head string) error {
	c := stack.Pull
	if c.Commit == "" || !stack.separate() {
		return errors.New("the request doesn't name the combined pull request")
	}
	if c.Into != target || stack.Members[0].Into != target {
		return errors.New("the stack isn't for " + target)
	}
	parents, err := r.git("--no-replace-objects", "show", "-s", "--format=%P %T", c.Commit)
	if err != nil {
		return err
	}
	base, _, _ := strings.Cut(parents, " ")
	if !isID(base) {
		return errors.New("the combined commit has no parents")
	}
	if _, err := r.git("--no-replace-objects", "merge-base", "--is-ancestor", base, head); err != nil {
		return errors.New("the combined commit isn't based on " + target)
	}
	seen, numbers := map[string]bool{c.Branch: true, target: true}, map[int]bool{c.Number: true}
	prev := base
	for i, m := range stack.Members {
		if seen[m.Branch] || numbers[m.Number] || m.Commit == prev {
			return fmt.Errorf("%s doesn't add anything to the stack, or is in it twice", m.Branch)
		}
		if i > 0 {
			if _, err := r.git("--no-replace-objects", "merge-base", "--is-ancestor", prev, m.Commit); err != nil {
				return fmt.Errorf("%s no longer contains %s", m.Branch, stack.Members[i-1].Branch)
			}
		}
		seen[m.Branch], numbers[m.Number], prev = true, true, m.Commit
	}
	tree, err := r.git("--no-replace-objects", "merge-tree", "--write-tree", base, prev)
	if err != nil || parents != base+" "+prev+" "+tree {
		return errors.New("the combined commit isn't a clean merge of the stack")
	}
	return nil
}

// consolidated says whether this is one pull request with a whole stack.
func (q Request) consolidated() bool {
	if q.landing != nil {
		return q.landing.separate()
	}
	return q.Combines // a request read from a published report
}

// Approval covers the exact combined pull request or every original PR. Neither
// overrides a draft, a change request, a stale head or an unrelated PR.
func (l *lander) stackApproval(u *unlanded, head string, q Request) (*Verdict, error) {
	return l.repo.inspectStack(u, head, q, l.report.Pulls, nil)
}

// An approval of a separate landing PR can cover every member. Check the
// exact reviews and original bases of all of them before allowing that.
func exactStackReview(m adapter.StackMember, open adapter.Pull) (string, *Verdict) {
	if open.Number != m.Number || open.Into != m.Into || open.Head != m.Commit || !strings.EqualFold(open.URL, m.URL) {
		return notReviewed, &Verdict{Reason: ReasonStackChanged, Why: fmt.Sprintf("waiting for matching head, base and repository on pull request #%d", m.Number)}
	}
	if open.Draft {
		return notReviewed, &Verdict{Reason: ReasonDraft, Pull: m.Number, Why: fmt.Sprintf("pull request #%d is still a draft", m.Number)}
	}
	approved := notReviewed
	for _, review := range open.Reviews {
		if review.Says == adapter.Changes {
			return notReviewed, &Verdict{Why: fmt.Sprintf("%s asked for changes in pull request #%d", review.By, m.Number), Reason: ReasonChangesRequested, Pull: m.Number, Refused: true}
		}
		if review.Says == adapter.Approved && review.Commit == m.Commit {
			if independentReviewer(open.Author, review.By) {
				approved = reviewedByOthers
			} else if approved == notReviewed {
				approved = reviewedByAuthor
			}
		}
	}
	return approved, nil
}

// recentAnswer is how old an answer about pull requests may be when work lands.
const recentAnswer = 10 * time.Second

// recheck says whether work may still land. A review, a pull request or a member of a stack
// can change while checks run, so it asks the forge again before the normal last check of
// the remote refs.
func (l *lander) recheck(ctx context.Context, head string, work []Request) (bool, error) {
	for _, q := range work {
		if l.changesFor(head, q).Feedback != "" {
			return false, nil
		}
	}
	stacked := slices.ContainsFunc(work, Request.consolidated)
	if !stacked && !slices.ContainsFunc(work, func(q Request) bool { return q.autoPull != 0 || l.report.Risks[q.SHA].PageReview }) && (l.report.Pulls == nil || time.Since(l.askPulls.at) < recentAnswer && !l.page.asksPulls(l.askPulls.at)) {
		return true, nil
	}
	scan, err := l.repo.scan(l.branch, head)
	if err != nil {
		return false, err
	}
	requests := scan.requests
	u, err := l.repo.indexTips(l.branch, head, scan)
	if err != nil {
		return false, err
	}
	config, err := l.repo.config(head)
	if err != nil {
		return false, err
	}
	l.askPulls = asking{}
	if err := l.learnPulls(ctx, config, u, requests); err != nil {
		return false, err
	}
	for _, q := range work {
		if q.autoPull != 0 && (!contains(requests, q.SHA) || !l.selected(q)) || l.cancelled(q) {
			return false, nil
		}
		if !q.consolidated() {
			if l.report.Risks[q.SHA].PageReview && !slices.ContainsFunc(requests, func(current Request) bool {
				return current.id() == q.id() && current.Branch == q.Branch && current.SHA == q.SHA
			}) {
				return false, nil
			}
			// What it builds on may be landing with it, so only its pull requests count. What
			// trib puts back or reverts by itself has none.
			if contains(requests, q.SHA) {
				if v, err := l.approval(u, config, head, q); err != nil || v != nil {
					return false, err
				}
			}
			continue
		}
		if v, err := l.waitsFor(u, config, head, q); err != nil || v != nil {
			return false, err
		}
	}
	return true, nil
}
