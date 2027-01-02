package server

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/getstackit/trib/internal/engine"
)

const approvePath = "/approve"
const requestChangesPath = "/request-changes"

// Older watchers interpret every item as approval. Only a watcher that
// explicitly asks for both decisions may receive requests for changes.
type reviewDesk struct {
	desk[engine.PageReview]
	changes time.Time
}

func (d *reviewDesk) supportsChanges() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return time.Since(d.changes) < collectedWithin
}

func (d *reviewDesk) collect(changes bool) []engine.PageReview {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.collected = time.Now()
	if changes {
		d.changes = d.collected
	} else {
		d.changes = time.Time{}
	}
	answers := d.fresh(d.collected)
	if !changes {
		answers = slices.DeleteFunc(answers, func(a engine.PageReview) bool { return a.Feedback != "" })
	}
	return answers
}

// Two writers may have the same confirmation open. Never replace a
// decision the watcher could already have picked up.
func (d *reviewDesk) decide(a engine.PageReview) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if time.Since(d.collected) >= collectedWithin || a.Feedback != "" && time.Since(d.changes) >= collectedWithin {
		return false
	}
	for _, old := range d.fresh(a.Time) {
		if old.ReviewTarget == a.ReviewTarget {
			return false
		}
	}
	d.asks = append(d.asks, decision[engine.PageReview]{ask: a, at: a.Time})
	return true
}

func (s pageStatus) canReview(target engine.ReviewTarget) bool {
	return s.Problem == "" && s.Snapshot != nil && s.Queue != nil && s.Queue.Error == "" &&
		slices.ContainsFunc(s.Queue.Requests, func(q engine.Request) bool {
			return q.Review != nil && *q.Review == target
		})
}

func review(d *reviewDesk, current func() pageStatus, notify func()) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := visitorOf(r)
		if v.name == "" || v.can != mayPromote {
			http.Error(w, "Sign in with push access to review this change.", http.StatusForbidden)
			return
		}
		var input struct {
			engine.ReviewTarget
			Feedback string `json:"feedback"`
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<10))
		if err != nil || json.Unmarshal(body, &input) != nil {
			http.Error(w, "Invalid review.", http.StatusBadRequest)
			return
		}
		a := engine.PageReview{ReviewTarget: input.ReviewTarget, By: v.name, Time: time.Now().UTC()}
		if r.URL.Path == requestChangesPath {
			a.Feedback = engine.ReviewFeedback(input.Feedback)
			if a.Feedback == "" || utf8.RuneCountInString(a.Feedback) > 500 {
				http.Error(w, "Describe what needs to change in 1 to 500 characters.", http.StatusBadRequest)
				return
			}
		} else if r.URL.Path != approvePath || input.Feedback != "" {
			http.Error(w, "Invalid review action.", http.StatusBadRequest)
			return
		}
		if !current().canReview(input.ReviewTarget) || !d.decide(a) {
			http.Error(w, "This review is no longer available. Refresh and check the current change.", http.StatusConflict)
			return
		}
		notify()
		w.WriteHeader(http.StatusAccepted)
	}
}
