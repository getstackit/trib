package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/engine"
)

func TestGuestsOnlyLook(t *testing.T) {
	f, p, b := signingIn(t)
	p.projects.Public = func(string) bool { return true }
	seen := visitor{}
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = visitorOf(r)
		if r.URL.Path == "/code.json" {
			http.Error(w, "fatal: /home/trib/repo is broken", http.StatusInternalServerError)
			return
		}
		io.WriteString(w, "here")
	})
	signIn := b.h
	b.h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/sign") {
			signIn.ServeHTTP(w, r)
			return
		}
		p.let(w, r, peoplePassword, page)
	})
	looks := func(who, name string) {
		t.Helper()
		for _, path := range []string{"/", "/page.js", "/v/1/page.js", "/commits/abc", "/status.json", "/live", engine.OutputPath} {
			if w := b.do("GET", path); w.Code != 200 || seen.name != name || seen.can != mayVisit {
				t.Errorf("%s gets %d at %s, as %+v", who, w.Code, path, seen)
			}
		}
		for path, method := range map[string]string{engine.AskedPath: "GET", engine.AskedMutesPath: "GET", engine.AskedReviewsPath: "GET", engine.WatchPath: "GET", engine.ChangesPath: "GET", "/metrics": "GET",
			engine.NewsPath: "POST", engine.OutputPath: "POST", "/promote": "POST", mutePath: "POST", approvePath: "POST", requestChangesPath: "POST", "/added-later": "GET", "/future.json": "HEAD", "/v/1/unknown.js": "GET", "/future": "DELETE"} {
			if w := b.do(method, path); w.Code != 401 && w.Code != 403 {
				t.Errorf("%s gets %d for %s %s", who, w.Code, method, path)
			}
		}
		if w := b.do("GET", "/code.json"); w.Code != 500 || w.Body.String() != "trib can't show that\n" {
			t.Errorf("%s learns why: %d %s", who, w.Code, w.Body)
		}
	}
	looks("a guest", "")

	// Signing in gives somebody who can't push nothing more, whatever the tool says about them.
	f.can = adapter.CanRead
	if w := b.signIn(t, "", "right"); w.Code != 303 {
		t.Fatalf("signing in: %d %s", w.Code, w.Body)
	}
	looks("somebody who can only read", "ann")
	f.down = true
	if w := b.do("GET", "/"); w.Code != 200 {
		t.Errorf("looking depends on the tool: %d", w.Code)
	}
	if w := b.do("POST", "/promote"); w.Code != 503 {
		t.Errorf("promoting while the tool is down: %d", w.Code)
	}
	f.down, f.can = false, adapter.CanPush
	if w := b.do("POST", "/promote"); w.Code != 200 || seen.can != mayPromote {
		t.Errorf("somebody who can push can't promote: %d", w.Code)
	}
}

func TestGuestsLeaveRoomForOthers(t *testing.T) {
	l := newLive()
	look := func(r *http.Request) int {
		ctx, stop := context.WithCancel(r.Context())
		stop() // so that it ends at once
		w := httptest.NewRecorder()
		l.handler(t.Context(), nil, nil).ServeHTTP(w, r.WithContext(ctx))
		return w.Code
	}
	l.viewers, l.waiters, l.status = guestStreams, 1, []byte("{}")
	l.stop = func() {}
	r := httptest.NewRequest("GET", "/live", nil)
	guest := r.WithContext(context.WithValue(r.Context(), visitorKey{}, visitor{can: mayVisit}))
	if code := look(guest); code != 503 {
		t.Errorf("a guest takes what is for others: %d", code)
	}
	o := newOutputs(l)
	o.viewers = guestStreams
	if o.join("one", streamsFor(guest)) != nil || o.join("one", streamsFor(r)) == nil {
		t.Error("the same about what checks print")
	}
}

func TestStatusForGuests(t *testing.T) {
	r := httptest.NewRequest("GET", "/status.json", nil)
	guest := r.WithContext(context.WithValue(r.Context(), visitorKey{}, visitor{can: mayVisit}))
	bad, good := []byte(`{"page":"a","problem":"no such host: secret.internal","future":"secret","asked":[{"with":"secret"}],"muting":["secret"]}`), []byte(`{"page":"a"}`)
	if got := string(statusFor(guest, bad)); strings.Contains(got, "secret") || !strings.Contains(got, `"problem":"trib`) || !strings.Contains(got, `"page":"a"`) {
		t.Error(got)
	}
	if string(statusFor(guest, good)) != string(good) || string(statusFor(r, bad)) != string(bad) {
		t.Error("it changes what it needn't")
	}
}

func TestGuestsNeedCurrentVisibility(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, p, b := signingIn(t)
		p.projects.Public = func(string) bool { return true }
		f.public = false
		check := func(want int) {
			t.Helper()
			if w := b.do("GET", "/status.json"); w.Code != want {
				t.Fatalf("got %d, want %d", w.Code, want)
			}
		}
		check(401)
		f.public = true
		time.Sleep(publicFor)
		check(200)
		before := f.asked
		time.Sleep(publicFor / 2)
		check(200)
		if f.asked != before {
			t.Fatal("each guest asks the adapter")
		}
		ended := make(chan bool, 2)
		for _, path := range []string{"/live", engine.OutputPath} {
			go func() {
				p.let(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil), peoplePassword, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					<-r.Context().Done()
					ended <- true
					if r.Context().Err() != context.DeadlineExceeded {
						t.Error("stream did not expire")
					}
				}))
			}()
		}
		synctest.Wait()
		f.public = false
		time.Sleep(publicFor / 2)
		synctest.Wait()
		if len(ended) != 2 {
			t.Fatal("streams outlived visibility")
		}
		check(401)
		f.public = true
		time.Sleep(publicFor)
		check(200)
		f.down = true
		time.Sleep(publicFor)
		check(401)
		f.down = false
		time.Sleep(askAgain)
		check(200)
	})
}
