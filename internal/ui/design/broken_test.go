package design

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A page whose script can't load has nothing to say, and waiting for that used to take the
// longest of all, for each page. Wait out the grace periods in our own browser while
// TestPageDesign measures the pages that do load.
func TestPageThatCannotLoadSaysWhy(t *testing.T) {
	t.Parallel()
	browser := open(t, findBrowser(t))
	scripts := map[string]string{
		"/clash.js":   `import { a } from "./good.js"; const a = 1;`,
		"/missing.js": `import "./gone.js";`,
		"/good.js":    `export const a = 1;`,
		// This one breaks and still says what it found.
		"/partly.js": `
			const width = innerWidth;
			setTimeout(() => {
				document.body.innerHTML = "<ul id=faults><li>" + width + " " + history.length + "</li></ul>";
				document.documentElement.dataset.faults = 1;
			}, 200);
			throw new Error("no");`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name := r.URL.Query().Get("script"); name != "" {
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<!DOCTYPE html><body><script type="module" src="/`+name+`"></script>`)
		} else if text, ok := scripts[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "text/javascript")
			io.WriteString(w, text)
		} else {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	for name, want := range map[string]string{"clash.js": "/clash.js:1: SyntaxError", "missing.js": "/gone.js: "} {
		began := time.Now()
		_, err := browser.faults(srv.URL+"/?script="+name, 400, 400)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q in it", name, err, want)
		}
		if took := time.Since(began); took > patience/3 {
			t.Errorf("%s took %s", name, took)
		}
	}
	// The same URL at a new width must report for the new document, with no history from earlier cases.
	for _, width := range []int{400, 800} {
		faults, err := browser.faults(srv.URL+"/?script=partly.js", width, 400)
		want := fmt.Sprintf("%d 1", width)
		if err != nil || len(faults) != 1 || faults[0] != want {
			t.Errorf("got %q, %v, want %q", faults, err, want)
		}
	}
}
