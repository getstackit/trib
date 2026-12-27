package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

func TestCommitStatus(t *testing.T) {
	req := adapter.StatusRequest{Commit: strings.Repeat("a", 40), Target: "main", URL: "https://example.com", State: "pending", Description: "in line"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got map[string]string
		if r.Method != "POST" || r.URL.Path != "/statuses/"+req.Commit || json.NewDecoder(r.Body).Decode(&got) != nil || got["context"] != "TRIB / main" || got["description"] != req.Description || got["target_url"] != req.URL || got["state"] != req.State {
			t.Error(r, got)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	repo := github.Repo{API: srv.URL}
	if err := sendStatus(t.Context(), repo, req); err != nil {
		t.Fatal(err)
	}
	req.Commit = "HEAD"
	if err := sendStatus(t.Context(), repo, req); err == nil {
		t.Fatal("accepted a moving ref")
	}
}
