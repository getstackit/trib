package server

import (
	"context"
	"net/http"
	"time"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/httpx"
	"github.com/getstackit/trib/internal/ui"
)

const firstDraft = `checks:
  checkout: test -s trib.yaml
stages:
  - name: fast
    checks: [checkout]
`

// FirstCheck serves the setup form inside a combined host. A worker password
// must never authorize running commands on another worker.
func FirstCheck(t *engine.Trib, project, password string) http.Handler {
	busy := make(chan struct{}, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, secret, _ := r.BasicAuth()
		if password == "" || !httpx.SameSecret(password, secret) {
			http.Error(w, "wrong password", http.StatusUnauthorized)
			return
		}
		draft := firstDraft
		switch r.Method {
		case http.MethodGet:
		case http.MethodPost:
			r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
			if err := r.ParseForm(); err != nil {
				http.Error(w, "Use a smaller draft of trib.yaml", http.StatusBadRequest)
				return
			}
			draft = r.PostForm.Get("draft")
			select {
			case busy <- struct{}{}:
				defer func() { <-busy }()
			default:
				http.Error(w, "Another draft is running. Try again when it finishes.", http.StatusConflict)
				return
			}
		default:
			http.Error(w, "only GET and POST", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		draw := func(part string, data any) {
			ui.FirstCheck.ExecuteTemplate(w, part, data)
			http.NewResponseController(w).Flush()
		}
		draw("start", project)
		if r.Method == http.MethodPost {
			ctx, stop := context.WithTimeout(r.Context(), time.Hour)
			defer stop()
			if err := t.FirstCheck(ctx, draft, func(line string) { draw("line", line) }); err != nil {
				draw("failure", err.Error())
			} else {
				draw("success", nil)
			}
		}
		draw("form", draft)
	})
}
