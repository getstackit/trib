package engine

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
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
	By       string    `json:"by"`
	Time     time.Time `json:"time"`
	Feedback string    `json:"feedback,omitempty"`
}

// ReviewFeedback is one line in queue output, events and the agent's handoff.
func ReviewFeedback(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}), " ")
}

func (a PageReview) current(target ReviewTarget) bool {
	age := time.Since(a.Time)
	return a.ReviewTarget == target && a.By != "" && age >= -time.Minute && age < AskFresh
}

// Only the authenticated page supplies new decisions. Re-read them at the
// landing gate because the request, target or pull may have changed.
func (l *lander) pageDecision(head string, q Request) PageReview {
	if l.page == nil || l.hotfix != "" {
		return PageReview{}
	}
	target, ok := q.reviewTarget(l.branch, head, l.report.Risks[q.SHA], l.report.Pulls)
	if !ok {
		return PageReview{}
	}
	l.page.mu.Lock()
	defer l.page.mu.Unlock()
	for _, a := range l.page.reviewsForWork {
		if a.current(target) {
			return a
		}
	}
	return PageReview{}
}

// A rejection survives a retry of the same commit, even with a new marker.
// Never recover an approval from a saved queue report.
func (l *lander) changesFor(head string, q Request) PageReview {
	if !l.usesRisk(q) {
		return PageReview{}
	}
	if a, ok := l.report.Changes[q.SHA]; ok {
		return a
	}
	return l.pageDecision(head, q)
}

func (l *lander) requestedChanges(head string, requests []Request) {
	var added map[string]PageReview
	for _, q := range requests {
		if l.report.returned(q.id()) != nil {
			continue
		}
		a := l.changesFor(head, q)
		if a.Feedback == "" {
			continue
		}
		if _, recorded := l.report.Changes[q.SHA]; !recorded {
			if added == nil {
				added = map[string]PageReview{}
			}
			added[q.SHA] = a
		}
		v := Verdict{Request: q.id(), Time: a.Time, Reason: ReasonChangesRequested,
			Why: fmt.Sprintf("%s requested changes to %s: %s", oneLine(a.By, 100), short(q.SHA), ReviewFeedback(a.Feedback))}
		l.report.Returned = append(l.report.Returned, v)
		l.keepPlace(q)
	}
	if len(added) > 0 {
		maps.Copy(added, l.report.Changes)
		l.report.Changes = added
	}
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

func (l *lander) pageReviewer(head string, q Request) string {
	a := l.pageDecision(head, q)
	if a.Feedback != "" {
		return ""
	}
	return oneLine(a.By, 100)
}

func (t *Trib) startReviews(ctx context.Context) func() {
	p := t.page
	poll := pollLoop{every: 30 * time.Second, wake: p.reviews, problem: "can't read reviews from the page"}
	return poll.start(ctx, t.out, func(bool) (bool, error) {
		var next []PageReview
		if code, err := p.get(ctx, AskedReviewsPath+"?changes=1", &next); err != nil {
			if code == http.StatusNotFound {
				return false, nil // older page
			}
			return false, err
		}
		p.mu.Lock()
		changed := !slices.Equal(p.reviewsForWork, next)
		p.reviewsForWork = next
		p.mu.Unlock()
		if changed {
			p.pushed.ring()
		}
		return false, nil
	})
}
