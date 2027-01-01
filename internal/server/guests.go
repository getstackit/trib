package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/ui"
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
func (p *people) isPublic(ctx context.Context, project string) bool {
	if p.projects.Public == nil {
		return false
	}
	for _, name := range p.projects.Names() {
		if (project == "" || project == name) && p.projects.Public(name) {
			if can, err := p.access(ctx, name, person{}, false); err == nil && can == mayVisit {
				return true
			}
		}
	}
	return false
}

// forGuests says what they can ask for: what the page does, and nothing that is for programs.
func forGuests(method, path string) bool {
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}
	switch path {
	case "/projects.json", "/status.json", "/live", engine.OutputPath, "/events.json", "/history.json", "/away.json",
		"/manifest.json", "/releases.json", "/tests.json", "/code.json", "/message.json", "/file.txt":
		return true
	}
	if IsView(path) {
		return true
	}
	// Only the files shipped with the dashboard and the host can be public assets.
	name, ok := strings.CutPrefix(path, "/")
	if !ok {
		return false
	}
	if rest, version := strings.CutPrefix(name, versioned); version {
		_, name, ok = strings.Cut(rest, "/")
		if !ok {
			return false
		}
	} else if rest, shared := strings.CutPrefix(name, "page/"); shared {
		name = rest
	} else if f, err := fs.Stat(ui.Host, name); err == nil && !f.IsDir() {
		return true
	}
	f, err := fs.Stat(ui.Dashboard, name)
	return err == nil && !f.IsDir()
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
	if path == "/live" || path == engine.OutputPath {
		// EventSource reconnects with a new access check when the current answer expires.
		project := visitorOf(r).project
		p.mu.Lock()
		a := p.known[inProject{project: project}]
		p.mu.Unlock()
		if a == nil {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		a.mu.Lock()
		left := publicFor - p.now().Sub(a.at)
		allowed := a.can == mayVisit && left > 0
		a.mu.Unlock()
		if !allowed {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		ctx, stop := context.WithTimeout(r.Context(), left)
		defer stop()
		r = r.WithContext(ctx)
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
	// Keep new status fields and pending operator decisions private by default.
	for key := range all {
		switch key {
		case "page", "hosted", "depot", "forge_adapter", "repo", "branch", "taken", "commits", "stages", "queue",
			"skipped", "settled", "test_book", "dials", "batchChecks":
		case "problem":
			all[key] = json.RawMessage(`"trib can't read the repository right now"`)
		default:
			delete(all, key)
		}
	}
	plain, err := json.Marshal(all)
	if err != nil {
		return nil
	}
	return plain
}
