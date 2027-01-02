package engine

import (
	"encoding/json"
	"flag"
	"testing"
	"time"
)

var reviewCases = flag.String("sim.review", "", "Review counterexamples from script/formal")

func TestReviewCounterexamples(t *testing.T) {
	runCounterexamples(t, *reviewCases, func(c protocolCase, t *testing.T) {
		l := &lander{Trib: &Trib{page: newPageLink(nil)}, branch: "main"}
		q := Request{Branch: "work", marker: "first", SHA: "original"}
		risk := Risk{ForHead: "base", PageReview: true, Approval: "sensitive"}
		l.report.Risks = map[string]Risk{"original": risk, "corrected": risk}
		recorded := false
		for _, action := range c.Actions {
			switch action {
			case "Reject", "ApproveFix":
				target, ok := q.reviewTarget("main", "base", risk, nil)
				if !ok {
					t.Fatal("no review target")
				}
				a := PageReview{ReviewTarget: target, By: "ann", Time: time.Now()}
				if action == "Reject" {
					a.Feedback = "fix this"
				}
				l.page.reviewsForWork = []PageReview{a}
			case "Resubmit":
				// The fast model retries once, then hands over the corrected commit.
				if q.marker == "first" {
					q.marker = "retry"
				} else {
					q.marker = "fix"
					q.SHA = "corrected"
				}
				data, err := json.Marshal(l.report)
				if err != nil {
					t.Fatal(err)
				}
				var restored QueueReport
				if err = json.Unmarshal(data, &restored); err != nil {
					t.Fatal(err)
				}
				l.report = restored
				l.report.trackRequests([]Request{q})
			case "Observe":
				l.requestedChanges("base", []Request{q})
				if q.marker == "first" && len(l.page.reviewsForWork) > 0 {
					recorded = true
				}
				if (l.report.returned(q.id()) != nil) != (recorded && q.SHA == "original") {
					t.Fatalf("wrong verdict for %s: %v", q.marker, l.report.Returned)
				}
				if l.pageReviewer("base", q) != "" && q.SHA != "corrected" {
					t.Fatal("rejection counted as approval")
				}
			default:
				t.Fatal(action)
			}
		}
	})
}
