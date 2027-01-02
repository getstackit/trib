package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/engine"
)

func TestApproveOnlyCurrentWorkAsSignedInWriter(t *testing.T) {
	var d desk[engine.PageReview]
	target := engine.ReviewTarget{Request: "a", Commit: "b", Head: "c"}
	s := pageStatus{Snapshot: &engine.Snapshot{Queue: &engine.Queue{Requests: []engine.Request{{Review: &target}}}}}
	n := 0
	h := approve(&d, func() pageStatus { return s }, func() { n++ })
	post := func(v visitor, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", approvePath, strings.NewReader(`{"request":"a","commit":"b","head":"c","by":"someone else"}`))
		h(w, r.WithContext(context.WithValue(r.Context(), visitorKey{}, v)))
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
	}
	writer := visitor{name: "ann", can: mayPromote}
	post(writer, 409)
	d.take()
	post(visitor{}, 403)
	post(visitor{name: "ann", can: mayLook}, 403)
	target.Head = "new"
	post(writer, 409)
	target.Head = "c"
	post(writer, 202)
	if got := d.take(); n != 1 || len(got) != 1 || got[0].By != "ann" || got[0].ReviewTarget != target || got[0].Time.IsZero() {
		t.Fatalf("decisions %+v, notified %d times", got, n)
	}
}
