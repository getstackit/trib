package server

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/engine"
)

// places and kinds are the paths that the page has for what people look at. A name follows
// each of the kinds. internal/ui/web/address.js says what they stand for.
var (
	places = []string{"history", "events", "needs", "groups", "away", "releases", "workers", "tests", "quarantine"}
	kinds  = []string{"promote", "stages", "commits", "runs", "dials", "workers", "output", "releases", "rollback"}
)

// placesOfWork are the paths of what is on its way, and formerPlaces those that they had under
// other names, for links to them. What is under releases was environments.
func placesOfWork() (paths []string) {
	for _, p := range engine.Places() {
		if p.Listed {
			paths = append(paths, p.Path())
		}
	}
	return paths
}

func formerPlaces() []string {
	paths := []string{"environments"}
	for _, p := range engine.Places() {
		paths = append(paths, p.Former...)
	}
	return paths
}

// addViews has the page answer for all of these.
func addViews(mux *http.ServeMux, page http.HandlerFunc) {
	mux.HandleFunc("GET /{$}", page)
	for _, place := range slices.Concat(places, placesOfWork(), formerPlaces()) {
		mux.HandleFunc("GET /"+place, page)
	}
	for _, kind := range kinds {
		mux.HandleFunc("GET /"+kind+"/{name...}", page)
	}
}

// IsView says whether the page is at a path.
func IsView(path string) bool {
	path, ok := strings.CutPrefix(path, "/")
	kind, _, named := strings.Cut(path, "/")
	return ok && (path == "" || slices.Contains(slices.Concat(places, placesOfWork(), formerPlaces()), path) || named && slices.Contains(kinds, kind))
}

// viewOf returns an address within the page, or nothing if that isn't one. So nobody can be
// sent to another site with it.
func viewOf(address string, isView func(path string) bool) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || !isView(u.Path) {
		return ""
	}
	return (&url.URL{Path: u.Path, RawQuery: u.RawQuery}).String()
}

// toRoot leads from a path back to where the page's files are. The page can be below another
// path, which only the browser knows.
func toRoot(path string) string {
	if n := strings.Count(path, "/") - 1; n > 0 {
		return strings.Repeat("../", n)
	}
	return "./"
}
