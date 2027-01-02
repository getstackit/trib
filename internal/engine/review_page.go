package engine

import (
	"context"
	"net/http"
	"slices"
	"time"
)

const AskedReviewsPath = "/asked-reviews.json"

// ReviewTarget binds a decision to one handover, including the target tree
// whose policy was evaluated and the pull request visible at review time.
type ReviewTarget struct {
	Request RequestID `json:"request"`
	Branch  string    `json:"branch"`
	Commit  string    `json:"commit"`
	Target  string    `json:"target"`
	Head    string    `json:"head"`
	Pull    int       `json:"pull,omitempty"`
}

type PageReview struct {
	ReviewTarget
	By   string    `json:"by"`
	Time time.Time `json:"time"`
}

func (q Request) reviewTarget(branch, head string, risk Risk, p *Pulls) (ReviewTarget, bool) {
	var target ReviewTarget
	if !risk.PageReview || risk.Approval == "" || head == "" || risk.ForHead != head ||
		q.marker == "" || !q.ordinary() || q.Of != "" || q.landing != nil || q.Combines || p != nil && p.Error != "" {
		return target, false
	}
	if p.has(q.Branch) {
		pr := p.Open[q.Branch]
		if pr.Head != q.SHA || pr.Into != branch || pr.Draft || pr.Number <= 0 {
			return target, false
		}
		target.Pull = pr.Number
	}
	target.Request, target.Branch, target.Commit = q.id(), q.Branch, q.SHA
	target.Target, target.Head = branch, head
	return target, true
}

// Consult the authenticated page separately at each gate. A saved queue report
// or a claim in a submission never carries a writer's approval.
func (l *lander) pageReviewer(head string, q Request) string {
	if l.page == nil || l.hotfix != "" {
		return ""
	}
	target, ok := q.reviewTarget(l.branch, head, l.report.Risks[q.SHA], l.report.Pulls)
	if !ok {
		return ""
	}
	l.page.mu.Lock()
	defer l.page.mu.Unlock()
	for _, a := range l.page.approved {
		if age := time.Since(a.Time); a.ReviewTarget == target && age >= -time.Minute && age < AskFresh {
			return oneLine(a.By, 100)
		}
	}
	return ""
}

func (t *Trib) startReviews(ctx context.Context) func() {
	p := t.page
	poll := pollLoop{every: 30 * time.Second, wake: p.reviews, problem: "can't read approvals from the page"}
	return poll.start(ctx, t.out, func(bool) (bool, error) {
		var next []PageReview
		if code, err := p.get(ctx, AskedReviewsPath, &next); err != nil {
			if code == http.StatusNotFound {
				return false, nil // older page
			}
			return false, err
		}
		p.mu.Lock()
		changed := !slices.Equal(p.approved, next)
		p.approved = next
		p.mu.Unlock()
		if changed {
			p.pushed.ring()
		}
		return false, nil
	})
}
