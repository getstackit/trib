package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

// checks is a GitHub that keeps check runs, unless the login may not write some of it.
func checks(t *testing.T, refuses ...string) (github.Repo, func() []check, *[]map[string]string) {
	t.Helper()
	var runs []check
	var statuses []map[string]string
	mux := http.NewServeMux()
	can := func(what string, do http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if slices.Contains(refuses, what) {
				http.Error(w, `{"message": "Resource not accessible by integration"}`, http.StatusForbidden)
				return
			}
			do(w, r)
		}
	}
	mux.HandleFunc("GET /commits/{sha}/check-runs", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("check_name") != "trib" {
			t.Error(r.URL)
		}
		json.NewEncoder(w).Encode(map[string]any{"check_runs": append([]check{{ID: 99, Name: "trib", External: "of another app", Status: "queued"}}, runs...)})
	})
	mux.HandleFunc("POST /check-runs", can("checks", func(w http.ResponseWriter, r *http.Request) {
		var c check
		if err := json.NewDecoder(r.Body).Decode(&c); err != nil || c.Head == "" {
			t.Error(c, err)
		}
		c.ID = int64(len(runs) + 1)
		runs = append(runs, c)
		w.WriteHeader(http.StatusCreated)
	}))
	mux.HandleFunc("PATCH /check-runs/{id}", can("checks", func(_ http.ResponseWriter, r *http.Request) {
		var c check
		if err := json.NewDecoder(r.Body).Decode(&c); err != nil || c.Head != "" || r.PathValue("id") != fmt.Sprint(len(runs)) {
			t.Error(r.PathValue("id"), c, err)
		}
		c.ID = int64(len(runs))
		runs[len(runs)-1] = c
	}))
	mux.HandleFunc("POST /statuses/{sha}", can("statuses", func(w http.ResponseWriter, r *http.Request) {
		var s map[string]string
		json.NewDecoder(r.Body).Decode(&s)
		statuses = append(statuses, s)
		w.WriteHeader(http.StatusCreated)
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return github.Repo{API: srv.URL}, func() []check { return slices.Clone(runs) }, &statuses
}

func TestOneCheckGoesAlong(t *testing.T) {
	repo, runs, statuses := checks(t)
	req := adapter.StatusRequest{Commit: strings.Repeat("a", 40), Target: "main", URL: "https://example.com"}
	for i, step := range []struct {
		state, place, text string
		is, ended          string
		runs               int
		hint               string
	}{
		{"pending", adapter.PlaceApproval, "Waits for an approval", "queued", "", 1, "/trib land"},
		{"pending", adapter.PlaceChecks, "2 of 3 checks passed", "in_progress", "", 1, "/trib cancel"},
		{"failure", adapter.PlaceBack, "Handed back: @ann broke ``` it", "completed", "failure", 1, "/trib retry"},
		{"pending", adapter.PlaceLine, "Next in line", "queued", "", 2, "/trib cancel"},
		{"success", adapter.PlaceLanded, "Landed", "completed", "success", 2, "Open trib"},
	} {
		req.State, req.Place, req.Description, req.Details = step.state, step.place, step.text, step.text
		for range 2 { // the second one has nothing new
			if err := tell(t.Context(), repo, req); err != nil {
				t.Fatal(err)
			}
		}
		all := runs()
		if len(all) != step.runs {
			t.Fatalf("step %d: %+v", i, all)
		}
		c := all[len(all)-1]
		if c.Status != step.is || c.Conclusion != step.ended || c.Output.Title != step.text || !strings.Contains(c.Output.Summary, step.hint) || !strings.Contains(c.Output.Summary, "\n"+step.text+"\n") {
			t.Errorf("step %d: %+v", i, c)
		}
	}
	if len(*statuses) > 0 {
		t.Error(*statuses)
	}
	if all := runs(); !strings.HasPrefix(all[0].Output.Summary, "````text\n") {
		t.Errorf("what trib heard gets out of its block: %q", all[0].Output.Summary)
	}
	req.Commit = "HEAD"
	if err := tell(t.Context(), repo, req); err == nil {
		t.Error("accepted a moving ref")
	}
}

func TestStatusWithoutChecks(t *testing.T) {
	repo, runs, statuses := checks(t, "checks")
	req := adapter.StatusRequest{Commit: strings.Repeat("a", 40), Target: "main", URL: "https://example.com", State: "pending", Description: "in line"}
	if err := tell(t.Context(), repo, req); err != nil || len(runs()) > 0 || len(*statuses) != 1 {
		t.Fatal(err, runs(), *statuses)
	}
	if got := (*statuses)[0]; got["context"] != "TRIB / main" || got["description"] != req.Description || got["target_url"] != req.URL || got["state"] != req.State {
		t.Error(got)
	}
	repo, _, _ = checks(t, "checks", "statuses")
	if err := tell(t.Context(), repo, req); err == nil || !strings.Contains(err.Error(), "read and write access to checks") {
		t.Error(err)
	}
}
