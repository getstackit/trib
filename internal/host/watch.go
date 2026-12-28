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

// forWorkers answers for a host that has no page. Workers are all that connect to it.
func (h *Host) forWorkers() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+engine.ProjectsPath, func(w http.ResponseWriter, r *http.Request) {
		if !h.worksForAll(r) {
			http.Error(w, "wrong password", http.StatusUnauthorized)
			return
		}
		names := []string{}
		for _, p := range h.Projects() {
			names = append(names, p.Name)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})
	mux.HandleFunc("/p/{name}/work/", h.toWork)
	// A worker from before there were several projects works for the first one.
	mux.HandleFunc("/work/", h.toFirst(h.toWork))
	return mux
}

func (h *Host) worksForAll(r *http.Request) bool {
	_, given, _ := r.BasicAuth()
	return h.Watching != nil && httpx.SameSecret(given, h.Watching.WorkPassword)
}

func (h *Host) worksFor(r *http.Request, name string) bool {
	_, given, _ := r.BasicAuth()
	return httpx.SameSecret(given, h.WorkPassword(name)) || h.worksForAll(r)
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

// scale starts and stops workers for all projects, if it is asked to.
func (h *Host) scale(ctx context.Context) {
	if h.Watching == nil || h.Watching.ScaleWith == "" {
		return
	}
	watches := func() map[string]string {
		at := map[string]string{}
		for _, p := range h.Projects() {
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
		if err := engine.ScaleShared(ctx, h.out.of("workers"), h.Watching.ScaleWith, h.Watching.Scale, h.Watching.WorkPassword, watches); err != nil {
			fmt.Fprintln(h.out.of("workers"), err)
		}
	}()
}
