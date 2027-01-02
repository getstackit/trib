package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

const approvePath = "/approve"

func (s pageStatus) canReview(target engine.ReviewTarget) bool {
	return s.Problem == "" && s.Snapshot != nil && s.Queue != nil && s.Queue.Error == "" &&
		slices.ContainsFunc(s.Queue.Requests, func(q engine.Request) bool {
			return q.Review != nil && *q.Review == target
		})
}

func approve(d *desk[engine.PageReview], current func() pageStatus, notify func()) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := visitorOf(r)
		if v.name == "" || v.can != mayPromote {
			http.Error(w, "Sign in with push access to approve this change.", http.StatusForbidden)
			return
		}
		var target engine.ReviewTarget
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&target); err != nil {
			http.Error(w, "Invalid approval.", http.StatusBadRequest)
			return
		}
		if !d.open() || !current().canReview(target) {
			http.Error(w, "This approval is no longer available. Refresh and check the current change.", http.StatusConflict)
			return
		}
		a := engine.PageReview{ReviewTarget: target, By: v.name, Time: time.Now().UTC()}
		d.put(a, a.Time, func(old engine.PageReview) bool { return old.Request == target.Request })
		notify()
		w.WriteHeader(http.StatusAccepted)
	}
}
