package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/getstackit/trib/internal/engine"
)

// People are those who sign in to a page with several projects. Each sees only the projects
// that they have access to.
type People struct {
	*people
	password string
}

// NewPeople gets the adapter that they sign in with ready. The password is for programs.
func NewPeople(ctx context.Context, password string, ask Asker, projects Projects) (*People, error) {
	if password == "" {
		return nil, errors.New("signing in needs " + engine.PasswordVariable + " too, which trib watch uses")
	}
	p, err := newPeople(ctx, engine.PeopleSecret(password), ask, projects)
	return &People{p, password}, err
}

// Add adds the pages for signing in and out.
func (p *People) Add(mux *http.ServeMux) { p.add(mux) }

// Let passes a request on to next if whoever sent it may do that.
func (p *People) Let(w http.ResponseWriter, r *http.Request, next http.Handler) {
	p.let(w, r, p.password, next)
}

// Sees says whether whoever sent a request can look at a project. If the tool doesn't say, they
// can't.
func (p *People) Sees(r *http.Request, project string) bool {
	if p.isPublic(project) {
		return true
	}
	s, ok := p.get(r, sessionCookie)
	if !ok {
		return false
	}
	can, err := p.may(r.Context(), project, s.Who, false)
	return err == nil && can > mayNothing
}

// IsGuest says whether Let passed a request on for somebody who isn't one of the project's people.
func IsGuest(r *http.Request) bool { return visitorOf(r).can == mayVisit }

// LetInFor says whether Let passed a request on for this project.
func LetInFor(r *http.Request, project string) bool {
	v, ok := r.Context().Value(visitorKey{}).(visitor)
	return ok && v.project == project
}

// SignedInAs says on a page who is looking at it.
func SignedInAs(index []byte, r *http.Request) []byte { return signedInAs(index, visitorOf(r)) }

// These tell the page of a project who signed in to the trib host in front of it.
const (
	personHeader = "Trib-Person"
	looksHeader  = "Trib-Only-Looks"
	guestHeader  = "Trib-Guest"
)

// PassOn has a request to a project's page say who sent it, whatever it said about that itself.
func PassOn(out, in *http.Request) {
	out.Header.Del(personHeader)
	out.Header.Del(looksHeader)
	out.Header.Del(guestHeader)
	v := visitorOf(in)
	if v.can == mayVisit {
		out.Header.Set(guestHeader, "yes")
	}
	if v.name != "" {
		out.Header.Del("Cookie") // what keeps them signed in is only for the host
		out.Header.Set(personHeader, url.QueryEscape(v.name))
		if v.can < mayPromote {
			out.Header.Set(looksHeader, "yes")
		}
	}
}

// passedOn reads that. Only a trib host has the password of a page that it runs.
func passedOn(r *http.Request) *http.Request {
	name, err := url.QueryUnescape(r.Header.Get(personHeader))
	guest := r.Header.Get(guestHeader) != ""
	if err != nil || name == "" && !guest {
		return r
	}
	v := visitor{name: name, can: mayPromote}
	if guest {
		v.can = mayVisit
	} else if r.Header.Get(looksHeader) != "" {
		v.can = mayLook
	}
	return r.WithContext(context.WithValue(r.Context(), visitorKey{}, v))
}
