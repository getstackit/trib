package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

const (
	// guestStreams is how many of the maxStreams guests can have, so that there are always some
	// left for the people of the project.
	guestStreams = 80
	// guestsAtOnce is how many answers trib works out for guests at the same time, since most
	// start git. One more waits for guestWait.
	guestsAtOnce = 8
	guestWait    = 10 * time.Second
)

// isPublic says whether anyone can look at a project or, without a name, at any of them.
func (p *people) isPublic(project string) bool {
	if p.projects.Public == nil {
		return false
	}
	for _, name := range p.projects.Names() {
		if (project == "" || project == name) && p.projects.Public(name) {
			return true
		}
	}
	return false
}

// forGuests says what they can ask for: what the page does, and nothing that is for programs.
func forGuests(method, path string) bool {
	return (method == http.MethodGet || method == http.MethodHead) && !forPrograms(method, path) && path != engine.ChangesPath
}

// letGuest passes on what a guest asks for.
func (p *people) letGuest(w http.ResponseWriter, r *http.Request, path string, next http.Handler) {
	if strings.HasSuffix(path, ".json") || strings.HasSuffix(path, ".txt") {
		select {
		case p.guests <- struct{}{}:
			defer func() { <-p.guests }()
		case <-r.Context().Done():
			return
		case <-time.After(guestWait):
			http.Error(w, "too many people are looking", http.StatusServiceUnavailable)
			return
		}
	}
	next.ServeHTTP(&guestWriter{ResponseWriter: w}, r)
}

// guestWriter keeps the reason from guests when something goes wrong, since that can have
// addresses and paths in it.
type guestWriter struct {
	http.ResponseWriter
	refused bool
}

func (w *guestWriter) WriteHeader(code int) {
	if code < http.StatusBadRequest || w.refused {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	w.refused = true
	w.Header().Del("Content-Encoding")
	http.Error(w.ResponseWriter, "trib can't show that", code)
}

func (w *guestWriter) Write(data []byte) (int, error) {
	if w.refused {
		return len(data), nil
	}
	return w.ResponseWriter.Write(data)
}

// Unwrap lets http.ResponseController flush and set deadlines.
func (w *guestWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// streamsFor is how many streams there can be when somebody wants one more.
func streamsFor(r *http.Request) int {
	if visitorOf(r).can == mayVisit {
		return guestStreams
	}
	return maxStreams
}

// statusFor leaves the reason for a problem out of a status for guests.
func statusFor(r *http.Request, status []byte) []byte {
	if visitorOf(r).can != mayVisit || status == nil {
		return status
	}
	var all map[string]json.RawMessage
	if json.Unmarshal(status, &all) != nil {
		return nil
	}
	if all["problem"] == nil {
		return status
	}
	all["problem"] = json.RawMessage(`"trib can't read the repository right now"`)
	plain, err := json.Marshal(all)
	if err != nil {
		return nil
	}
	return plain
}
