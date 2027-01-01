package host

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/httpx"
)

// forWorkers answers on the listener reserved for workers.
func (h *Host) forWorkers() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+engine.ProjectsPath, func(w http.ResponseWriter, r *http.Request) {
		_, given, _ := r.BasicAuth()
		pool, ok := h.poolFor(given)
		if !ok {
			http.Error(w, "wrong password", http.StatusUnauthorized)
			return
		}
		names := []string{}
		for _, p := range h.Projects() {
			if pool.allows(p) {
				names = append(names, p.Name)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})
	mux.HandleFunc("/p/{name}/work/", h.toWork)
	return mux
}

func (h *Host) worksFor(r *http.Request, p Project) bool {
	_, given, _ := r.BasicAuth()
	if len(h.pools) == 0 && httpx.SameSecret(given, h.WorkPassword(p.Name)) {
		return true
	}
	pool, ok := h.poolFor(given)
	return ok && pool.allows(p)
}

// pageOf returns the address of a project's page that its watch asks, or nothing.
func (h *Host) pageOf(name string) string { return h.under(h.Watching.Page, name) }

// under returns the address of a project on the page of all of them, or nothing.
func (h *Host) under(page, name string) string {
	page = strings.TrimSuffix(page, "/")
	if page == "" || h.isFirst(name) {
		return page
	}
	return page + "/p/" + name
}

// scale starts and stops workers for the pool using TRIB_WORK_PASSWORD, if it is asked to.
func (h *Host) scale(ctx context.Context) {
	if h.ScaleWith == "" {
		return
	}
	pool, ok := h.poolFor(h.PoolPassword)
	if !ok {
		return
	}
	watches := func() map[string]string {
		at := map[string]string{}
		for _, p := range h.Projects() {
			if !pool.allows(p) {
				continue
			}
			if r := h.runner(p.Name); r != nil {
				if _, work, _ := r.at(); work != "" {
					at["http://"+work] = h.WorkPassword(p.Name)
					continue
				}
			}
			at["http://"+p.Name+".invalid"] = "" // so that it counts as one that may have work
		}
		return at
	}
	go func() {
		if err := engine.ScaleShared(ctx, h.out.of("workers"), h.ScaleWith, h.Scale, h.PoolPassword, watches); err != nil {
			fmt.Fprintln(h.out.of("workers"), err)
		}
	}()
}
