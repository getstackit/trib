package server

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/httpx"
	"github.com/getstackit/trib/internal/ui"
)

const (
	// signedInFor is how long someone stays signed in after they last used the page, give or
	// take renewAfter, and signInWithin how long they have to come back from the tool. It can be
	// long, since what they can do is asked again after accessFor.
	signedInFor  = 30 * 24 * time.Hour
	renewAfter   = time.Hour
	signInWithin = 10 * time.Minute
	// Only fresh answers grant access. Share one visibility check among all guests.
	accessFor = 5 * time.Minute
	publicFor = time.Minute
	askAgain  = 30 * time.Second
	// signInsAtOnce is how many sign-ins the adapter works on at the same time. Anyone can
	// start one.
	signInsAtOnce = 4

	sessionCookie = "trib-session"
	startCookie   = "trib-sign-in"
)

// people lets those who have access to the repository use the page, with their own account at
// the team's tool. Nothing here is kept on disk: who somebody is stays in their browser, signed.
type people struct {
	ask      Asker
	projects Projects
	secret   []byte
	tool     string // its name, for people
	now      func() time.Time
	slots    chan struct{}
	guests   chan struct{}

	mu    sync.Mutex
	known map[inProject]*access
}

// Asker has the adapter answer a question, about a project if it has a name.
type Asker func(ctx context.Context, project string, question any, answer adapter.Answer) error

// Projects are those that somebody can sign in for at one address.
type Projects struct {
	// Names returns all of them.
	Names func() []string
	// At says which one a path is about, and the path within its page. Without a name it is
	// for whoever can look at any of them.
	At func(path string) (name, within string)
	// Public says which ones anyone can look at, also without signing in. If it is nil, none.
	Public func(name string) bool
}

// theOne is for a page of one project, which needs no name.
var theOne = Projects{Names: func() []string { return []string{""} }, At: func(path string) (string, string) { return "", path }}

// inProject is an account together with a project it may do something in.
type inProject struct {
	person
	project string
}

// person is an account at the tool.
type person struct{ ID, Name string }

// access is what trib knows about what somebody can do.
type access struct {
	mu      sync.Mutex // held while the adapter is asked
	can     may
	at      time.Time // when the tool said so, or zero
	tried   time.Time // when it couldn't be asked
	problem error     // why not
}

// may is what somebody can do on the page.
type may int

const (
	mayNothing may = iota
	mayVisit       // look as a guest, which anyone can if a project is public
	mayLook
	mayPromote
)

// mayDo decides that. Anyone can read a public repository, so that is no reason to show them
// the page. Whoever can push can promote with trib promote anyway.
func mayDo(a adapter.PersonAnswer) may {
	switch {
	case a.Can == adapter.CanPush:
		return mayPromote
	case a.Can == adapter.CanRead && !*a.Public:
		return mayLook
	}
	return mayNothing
}

func newPeople(ctx context.Context, secret []byte, ask Asker, projects Projects) (*people, error) {
	p := &people{ask: ask, projects: projects, secret: secret, now: time.Now, slots: make(chan struct{}, signInsAtOnce), guests: make(chan struct{}, guestsAtOnce), known: map[inProject]*access{}}
	// Better not to start than to find out when somebody signs in.
	var a adapter.SignInAnswer
	err := ask(ctx, "", adapter.SignInRequest{Version: adapter.Version, Ask: "sign-in", Back: "https://trib.invalid/signed-in", State: "state", Challenge: challenge("")}, &a)
	p.tool = a.Tool
	return p, err
}

// may says what somebody can do in a project, or the most that they can do in any of them.
// now asks the tool for it, whatever it said a moment ago.
func (p *people) may(ctx context.Context, project string, who person, now bool) (can may, problem error) {
	all := p.projects.Names()
	if slices.Contains(all, project) {
		return p.mayIn(ctx, project, who, now)
	}
	if project != "" {
		return mayNothing, nil // the same as for one that they can't look at
	}
	for _, project := range all {
		here, err := p.mayIn(ctx, project, who, now)
		if err != nil {
			problem = err
		}
		can = max(can, here)
	}
	if can > mayNothing {
		problem = nil
	}
	return can, problem
}

func (p *people) mayIn(ctx context.Context, project string, who person, now bool) (may, error) {
	can, err := p.access(ctx, project, who, now)
	if can == mayNothing && p.isPublic(ctx, project) {
		can = mayVisit
		if !now { // then it is about looking, and the answer doesn't matter for that
			err = nil
		}
	}
	return can, err
}

// access is what the tool says about that.
func (p *people) access(ctx context.Context, project string, who person, now bool) (may, error) {
	key := inProject{who, project}
	p.mu.Lock()
	a := p.known[key]
	if a == nil {
		for other, old := range p.known { // forget what is too old to count
			if old.mu.TryLock() {
				if p.now().Sub(old.at) > accessFor && p.now().Sub(old.tried) > accessFor {
					delete(p.known, other)
				}
				old.mu.Unlock()
			}
		}
		a = &access{}
		p.known[key] = a
	}
	p.mu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if !now && p.now().Sub(a.at) < key.validFor() {
		return a.can, nil
	}
	if now || p.now().Sub(a.tried) >= askAgain {
		var answer adapter.PersonAnswer
		// Others may be waiting for this too, so it goes on if this one leaves.
		err := p.ask(context.WithoutCancel(ctx), project, adapter.PersonRequest{Version: adapter.Version, Ask: "person", Remote: "origin", ID: who.ID, Name: who.Name}, &answer)
		if err == nil && answer.Public == nil {
			err = errors.New("missing repository visibility")
		}
		if err == nil {
			can := mayDo(answer)
			if who == (person{}) {
				can = mayNothing
				if *answer.Public {
					can = mayVisit
				}
			}
			a.can, a.at, a.tried, a.problem = can, p.now(), time.Time{}, nil
			return a.can, nil
		}
		a.at = time.Time{}
		a.tried, a.problem = p.now(), err
		log.Printf("can't ask %s what %s can do%s: %v", p.tool, who.Name, in(project), err)
	}
	return mayNothing, a.problem
}

func in(project string) string {
	if project == "" {
		return ""
	}
	return " in " + project
}

// viewOf returns an address of a page here, or nothing if that isn't one.
func (p *people) viewOf(address string) string {
	return viewOf(address, func(path string) bool {
		_, within := p.projects.At(path)
		return IsView(within)
	})
}

// sealed is what a browser keeps. Kind keeps one cookie from being taken for another.
type sealed struct {
	Kind string    `json:"kind"`
	Ends time.Time `json:"ends"`
	Who  person    `json:"who,omitzero"`
	// These are for someone who is on the way to the tool.
	State    string `json:"state,omitempty"`
	Verifier string `json:"verifier,omitempty"`
	View     string `json:"view,omitempty"` // what they wanted to look at, as an address within the page
}

func (p *people) sign(data string) string {
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (p *people) put(w http.ResponseWriter, r *http.Request, s sealed) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	text := base64.RawURLEncoding.EncodeToString(data)
	http.SetCookie(w, cookie(r, s.Kind, text+"."+p.sign(text), int(s.Ends.Sub(p.now()).Seconds())))
	return nil
}

func (p *people) get(r *http.Request, kind string) (s sealed, ok bool) {
	c, err := r.Cookie(cookieName(r, kind))
	if err != nil {
		return s, false
	}
	text, signature, _ := strings.Cut(c.Value, ".")
	if !hmac.Equal([]byte(signature), []byte(p.sign(text))) {
		return s, false
	}
	data, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || json.Unmarshal(data, &s) != nil {
		return sealed{}, false
	}
	return s, s.Kind == kind && p.now().Before(s.Ends)
}

// cookieName has a prefix that keeps other sites under the same domain from setting it. See
// https://developer.mozilla.org/docs/Web/HTTP/Reference/Headers/Set-Cookie#cookie_prefixes.
func cookieName(r *http.Request, kind string) string {
	if httpx.Secure(r) {
		return "__Host-" + kind
	}
	return kind
}

func cookie(r *http.Request, kind, value string, seconds int) *http.Cookie {
	return &http.Cookie{Name: cookieName(r, kind), Value: value, Path: "/", MaxAge: seconds,
		Secure: httpx.Secure(r), HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// add adds the pages for signing in and out.
func (p *people) add(mux *http.ServeMux) {
	mux.HandleFunc("GET /sign-in", p.limited(p.start))
	mux.HandleFunc("GET /signed-in", p.limited(p.back))
	sameSite := http.NewCrossOriginProtection()
	mux.Handle("POST /sign-out", sameSite.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, cookie(r, sessionCookie, "", -1))
		w.WriteHeader(http.StatusNoContent)
	})))
	// The page for signing in needs these.
	for _, name := range []string{"/page.css", "/styles/{file}", "/parts/account.css", "/favicon.svg", "/icon.png"} {
		mux.Handle("GET "+name, http.FileServerFS(ui.Dashboard))
	}
}

func (p *people) limited(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case p.slots <- struct{}{}:
			defer func() { <-p.slots }()
			h(w, r)
		default:
			p.page(w, http.StatusServiceUnavailable, "", "Too many people are signing in right now. Try again in a moment.")
		}
	}
}

// start sends someone to the tool.
func (p *people) start(w http.ResponseWriter, r *http.Request) {
	s := sealed{Kind: startCookie, Ends: p.now().Add(signInWithin), State: rand.Text(), Verifier: rand.Text() + rand.Text(), View: p.viewOf(r.URL.Query().Get("to"))}
	if len(s.View) > 1000 { // a browser wouldn't keep it
		s.View = ""
	}
	var a adapter.SignInAnswer
	err := p.ask(r.Context(), "", adapter.SignInRequest{Version: adapter.Version, Ask: "sign-in", Back: httpx.Home(r) + "/signed-in", State: s.State, Challenge: challenge(s.Verifier)}, &a)
	if err == nil {
		err = p.put(w, r, s)
	}
	if err != nil {
		log.Printf("can't send someone to %s: %v", p.tool, err)
		p.page(w, http.StatusBadGateway, "", "That didn’t work. The log of trib serve says why.")
		return
	}
	http.Redirect(w, r, a.URL, http.StatusSeeOther)
}

// back is where the tool sends them afterwards.
func (p *people) back(w http.ResponseWriter, r *http.Request) {
	s, ok := p.get(r, startCookie)
	http.SetCookie(w, cookie(r, startCookie, "", -1))
	query := map[string]string{}
	for name, values := range r.URL.Query() {
		query[name] = values[0]
	}
	if !ok || !hmac.Equal([]byte(query["state"]), []byte(s.State)) {
		p.page(w, http.StatusBadRequest, "", "That took too long, or began in another browser. Try again.")
		return
	}
	var a adapter.SignedInAnswer
	if err := p.ask(r.Context(), "", adapter.SignedInRequest{Version: adapter.Version, Ask: "signed-in", Query: query, Back: httpx.Home(r) + "/signed-in", Verifier: s.Verifier}, &a); err != nil {
		log.Printf("couldn't sign someone in with %s: %v", p.tool, err)
		p.page(w, http.StatusBadGateway, s.View, "You’re not signed in: "+err.Error())
		return
	}
	who := person{a.ID, a.Name}
	switch can, err := p.may(r.Context(), "", who, true); {
	case err != nil && can == mayNothing:
		p.page(w, http.StatusBadGateway, s.View, fmt.Sprintf("%s didn’t say what %s can do here. The log of trib serve says why.", p.tool, who.Name))
	case can == mayNothing:
		p.page(w, http.StatusForbidden, s.View, noAccess(who))
	default:
		if err := p.put(w, r, sealed{Kind: sessionCookie, Ends: p.now().Add(signedInFor), Who: who}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, cmp.Or(s.View, "/"), http.StatusSeeOther)
	}
}

func noAccess(who person) string {
	return who.Name + " can’t open this page. It is for people who can push to the repository, or read it if it is private."
}

// page asks someone to sign in.
func (p *people) page(w http.ResponseWriter, status int, view, problem string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	ui.SignIn.Execute(w, struct{ Tool, Problem, View string }{p.tool, problem, view})
}

// visitor is somebody who signed in, or a guest. Without a name nobody did.
type visitor struct {
	name string
	can  may
	// project is the one that they were let in for.
	project string
}

type visitorKey struct{}

func visitorOf(r *http.Request) visitor {
	v, _ := r.Context().Value(visitorKey{}).(visitor)
	return v
}

// forTribWatch says whether only trib watch, which has the password, may do something. Asking
// for what people decided makes the page think that somebody will do it. All that people can
// change here is what runs in an environment, which tests are muted and which changes they approve.
func forTribWatch(method, path string) bool {
	if method == http.MethodGet || method == http.MethodHead {
		return path == engine.AskedPath || path == engine.AskedMutesPath || path == engine.AskedReviewsPath || path == engine.WatchPath
	}
	return path != "/promote" && path != mutePath && path != approvePath && path != requestChangesPath
}

// forPrograms says whether the password opens something. People sign in instead, or a password
// that several know would let in somebody who lost access, and nobody could tell who promoted.
func forPrograms(method, path string) bool { return forTribWatch(method, path) || path == "/metrics" }

// let passes a request on to next if whoever sent it may do that. The password is for programs.
func (p *people) let(w http.ResponseWriter, r *http.Request, password string, next http.Handler) {
	refused := ""
	project, path := p.projects.At(r.URL.Path)
	if s, ok := p.get(r, sessionCookie); ok && !forTribWatch(r.Method, path) {
		promoting := r.Method != http.MethodGet && r.Method != http.MethodHead
		switch can, err := p.may(r.Context(), project, s.Who, promoting); {
		case err != nil && promoting:
			http.Error(w, fmt.Sprintf("%s doesn't say what %s can do right now, so try again in a moment", p.tool, s.Who.Name), http.StatusServiceUnavailable)
			return
		case err != nil:
			refused = fmt.Sprintf("%s doesn’t say what %s can do here right now.", p.tool, s.Who.Name)
		case can == mayNothing:
			refused = noAccess(s.Who)
		case promoting && can < mayPromote:
			http.Error(w, s.Who.Name+" can look at this, but only people who can push to the repository can change anything", http.StatusForbidden)
			return
		case can == mayVisit && !forGuests(r.Method, path):
			refused = noAccess(s.Who)
		default:
			if ends := p.now().Add(signedInFor); ends.Sub(s.Ends) >= renewAfter {
				s.Ends = ends
				if err := p.put(w, r, s); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
			}
			ctx, stop := context.WithDeadline(context.WithValue(r.Context(), visitorKey{}, visitor{s.Who.Name, can, project}), s.Ends)
			defer stop()
			if can == mayVisit {
				p.letGuest(w, r.WithContext(ctx), path, next)
			} else {
				p.serveView(w, r.WithContext(ctx), path, s.Who, next)
			}
			return
		}
	}
	if _, given, _ := r.BasicAuth(); forPrograms(r.Method, path) && httpx.SameSecret(given, password) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), visitorKey{}, visitor{project: project})))
		return
	}
	if forGuests(r.Method, path) && p.isPublic(r.Context(), project) {
		p.letGuest(w, r.WithContext(context.WithValue(r.Context(), visitorKey{}, visitor{can: mayVisit, project: project})), path, next)
		return
	}
	if r.Method == http.MethodGet && IsView(path) {
		view := p.viewOf(r.URL.RequestURI())
		if view == "/" {
			view = ""
		}
		p.page(w, http.StatusUnauthorized, view, refused)
		return
	}
	http.Error(w, "sign in first", http.StatusUnauthorized)
}

// serveView limits a stream to the time left on the permission that opened it.
// EventSource reconnects through the usual access check. A signed-in guest uses
// the repository's public visibility, just like someone without a session.
func (p *people) serveView(w http.ResponseWriter, r *http.Request, path string, who person, next http.Handler) {
	switch path {
	case "/live", engine.OutputPath, engine.ChangesPath:
		v := visitorOf(r)
		left := p.timeLeft(inProject{who, v.project}, v.can)
		if left <= 0 {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		ctx, stop := context.WithTimeout(r.Context(), left)
		defer stop()
		r = r.WithContext(ctx)
	}
	next.ServeHTTP(w, r)
}

func (p *people) timeLeft(key inProject, can may) time.Duration {
	p.mu.Lock()
	a := p.known[key]
	p.mu.Unlock()
	if a == nil {
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.can != can || a.problem != nil {
		return 0
	}
	return key.validFor() - p.now().Sub(a.at)
}

func (key inProject) validFor() time.Duration {
	if key.person == (person{}) {
		return publicFor
	}
	return accessFor
}

// openPeople gets the adapter that people sign in with ready.
func openPeople(ctx context.Context, t *engine.Trib, name, password string, public, hosted bool) (*people, error) {
	switch {
	case hosted:
		return nil, errors.New("people sign in to trib host itself, not to the pages that it has")
	case password == "":
		return nil, fmt.Errorf("-people needs %s too, which trib watch uses", engine.PasswordVariable)
	}
	projects := theOne
	projects.Public = func(string) bool { return public }
	p, err := newPeople(ctx, engine.PeopleSecret(password), func(ctx context.Context, _ string, question any, answer adapter.Answer) error {
		return t.AskPeople(ctx, name, question, answer)
	}, projects)
	if err != nil {
		return nil, fmt.Errorf("-people %s: %w", name, err)
	}
	return p, nil
}
