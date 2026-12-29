package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapters/internal/github"
)

func TestOnlyUpdatesThePromotedReleaseOnce(t *testing.T) {
	body := "Upgrade with care"
	writes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.Method + " " + req.URL.Path {
		case "GET /releases/tags/v1.2.3":
			json.NewEncoder(w).Encode(map[string]any{"id": 42, "html_url": "https://example/v1.2.3", "body": body})
		case "PATCH /releases/42":
			var patch map[string]string
			if err := json.NewDecoder(req.Body).Decode(&patch); err != nil || len(patch) != 1 {
				t.Errorf("patch %v: %v", patch, err)
			}
			body = patch["body"]
			writes++
		default:
			t.Errorf("unexpected request %s", req.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	repo := github.Repo{API: server.URL, Web: "https://example"}
	r := release{With: map[string]string{"stable_version": "1.2.3"}, Commit: "bbbb", From: "aaaa", Changes: []change{{SHA: "bbbb", Title: "Ship it"}, {Title: "Undone", Gone: "reverted"}}}
	if update(t.Context(), repo, r) == nil {
		t.Error("updated the wrong release")
	}
	r.URL = "https://example/v1.2.3"
	for range 2 {
		if err := update(t.Context(), repo, r); err != nil {
			t.Fatal(err)
		}
	}
	if writes != 1 || !strings.HasPrefix(body, "Upgrade with care") || !strings.Contains(body, "Ship it") || strings.Contains(body, "Undone") || !strings.Contains(body, "compare/aaaa...bbbb") {
		t.Fatalf("wrote %d times: %s", writes, body)
	}
}

func TestIgnoreOtherStages(t *testing.T) {
	if err := run(t.Context(), strings.NewReader(`{"event":"promoted","stage":"production"}`), ""); err != nil {
		t.Fatal(err)
	}
}
