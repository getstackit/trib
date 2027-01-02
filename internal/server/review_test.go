package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

func TestApproveOnlyCurrentWorkAsSignedInWriter(t *testing.T) {
	var d reviewDesk
	target := engine.ReviewTarget{Request: "a", Commit: "b", Head: "c"}
	s := pageStatus{Snapshot: &engine.Snapshot{Queue: &engine.Queue{Requests: []engine.Request{{Review: &target}}}}}
	n := 0
	h := review(&d, func() pageStatus { return s }, func() { n++ })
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

func TestRequestChanges(t *testing.T) {
	var d reviewDesk
	target := engine.ReviewTarget{Request: "req", Commit: "abc", Head: "head", Pull: 57}
	s := pageStatus{Snapshot: &engine.Snapshot{Queue: &engine.Queue{Requests: []engine.Request{{Review: &target}}}}}
	n := 0
	h := review(&d, func() pageStatus { return s }, func() { n++ })
	writer := visitor{name: "ann", can: mayPromote}
	post := func(v visitor, path, feedback string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", path, strings.NewReader(`{"request":"req","commit":"abc","head":"head","pull":57,"by":"fake","feedback":"`+feedback+`"}`))
		h(w, r.WithContext(context.WithValue(r.Context(), visitorKey{}, v)))
		if w.Code != want {
			t.Fatalf("%s: got %d, want %d: %s", path, w.Code, want, w.Body)
		}
	}
	d.collect(false)
	post(writer, requestChangesPath, "fix", 409)
	d.collect(true)
	post(visitor{}, requestChangesPath, "fix", 403)
	post(visitor{name: "reader", can: mayLook}, requestChangesPath, "fix", 403)
	post(writer, requestChangesPath, `   \n\u001b\u200b`, 400)
	post(writer, requestChangesPath, strings.Repeat("a", 501), 400)
	post(writer, approvePath, "fix", 400)
	target.Pull = 58
	post(writer, requestChangesPath, "fix", 409)
	target.Pull = 57
	post(writer, requestChangesPath, ` shorten\n the timeout `, 202)
	post(writer, approvePath, "", 409)
	post(writer, requestChangesPath, "different", 409)
	if got := d.collect(false); len(got) > 0 || d.supportsChanges() {
		t.Fatalf("old watcher saw rejection: %+v", got)
	}
	if got := d.collect(true); n != 1 || len(got) != 1 || got[0].By != "ann" || got[0].Feedback != "shorten the timeout" || got[0].ReviewTarget != target {
		t.Fatalf("review: %+v, notified %d times", got, n)
	}
}

func TestOnlyOneReviewWins(t *testing.T) {
	var d reviewDesk
	d.collect(true)
	target := engine.ReviewTarget{Request: "req"}
	a := engine.PageReview{ReviewTarget: target, By: "ann", Time: time.Now()}
	b := a
	b.Feedback = "fix"
	results := make(chan bool, 2)
	go func() { results <- d.decide(a) }()
	go func() { results <- d.decide(b) }()
	first, second := <-results, <-results
	if first == second || len(d.collect(true)) != 1 {
		t.Fatal("expected one decision")
	}
}
