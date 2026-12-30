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

func TestPreviewGroupsReleaseChanges(t *testing.T) {
	const review = `{"stage":"release","from":"aaaa","to":{"sha":"bbbb"},"changes":[
		{"sha":"1111","branch":"fix/broken","title":"Fix a crash"},
		{"sha":"2222","branch":"feat/new","title":"A new flag"},
		{"sha":"3333","title":"feat(cli)!: drop a flag"},
		{"sha":"4444","title":"fix(ui): undone","gone":"reverted"},
		{"sha":"5555","title":"Tidy up"},
		{"sha":"6666","title":"fix(ui): second fix"}]}`
	var out strings.Builder
	if err := preview(strings.NewReader(review), &out); err != nil {
		t.Fatal(err)
	}
	rest := out.String()
	if strings.Contains(rest, "undone") {
		t.Fatal(rest)
	}
	for _, want := range []string{"### Breaking changes", "drop a flag", "### Features", "A new flag", "### Fixes", "Fix a crash", "second fix", "### Other changes", "Tidy up", "compare/aaaa...bbbb"} {
		var found bool
		if _, rest, found = strings.Cut(rest, want); !found {
			t.Fatalf("missing or misplaced %q in %s", want, out.String())
		}
	}
	for _, bad := range []string{`{}`, `{"stage":"production","to":{"sha":"aaa"}}`, `{"stage":"release","to":{"sha":"aaa"},"back":true}`} {
		if err := preview(strings.NewReader(bad), &out); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
