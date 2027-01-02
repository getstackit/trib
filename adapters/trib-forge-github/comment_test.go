package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

func TestLandingComment(t *testing.T) {
	head := strings.Repeat("b", 40)
	req := adapter.StatusRequest{Commit: head, Number: 7, State: "pending", Place: adapter.PlaceApproval, Description: "Waits for an approval", URL: "https://trib.example.com"}
	var own comment
	var posts, changes int
	var draft bool
	mux := http.NewServeMux()
	mux.HandleFunc("GET /pulls/7", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"state":"open","draft":%t,"head":{"sha":%q,"repo":{"full_name":"o/r"}},"base":{"repo":{"full_name":"o/r"}}}`, draft, head)
	})
	mux.HandleFunc("GET /issues/7/comments", func(w http.ResponseWriter, _ *http.Request) {
		// A copy in a person's comment mustn't be overwritten.
		comments := []comment{{ID: 87, User: &github.User{Login: "ann", Type: "User"}, Body: landingComment(req)}}
		if own.ID != 0 {
			comments = append(comments, own)
		}
		json.NewEncoder(w).Encode(comments)
	})
	write := func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&own); err != nil {
			t.Error(err)
		}
		if r.Method == "POST" {
			posts++
			own.ID, own.User = 123, &github.User{Login: "watcher[bot]", Type: "Bot"}
		} else {
			changes++
		}
		json.NewEncoder(w).Encode(own)
	}
	mux.HandleFunc("POST /issues/7/comments", write)
	mux.HandleFunc("PATCH /issues/comments/123", write)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	report := func() {
		t.Helper()
		if err := postProgress(t.Context(), github.Repo{API: srv.URL}, req, "watcher"); err != nil {
			t.Fatal(err)
		}
	}
	draft = true
	report()
	if posts != 0 {
		t.Fatal("posted on draft")
	}
	draft = false
	report()
	report()
	if posts != 1 || changes != 0 || !strings.Contains(own.Body, approveBox) || !strings.Contains(own.Body, req.URL) {
		t.Fatal(posts, changes, own)
	}
	req.ApprovedBy, req.Place, req.Description = "ann", adapter.PlaceLine, "Next in line"
	report()
	if !strings.Contains(own.Body, cancelBox) || !strings.Contains(own.Body, "ann") || strings.Contains(own.Body, approveBox) {
		t.Fatal(own)
	}
	req.State, req.Place, req.Description = "success", adapter.PlaceLanded, "Landed on main as abc1234"
	report()
	if strings.Contains(own.Body, "- [ ]") || !strings.Contains(own.Body, "abc1234") {
		t.Fatal(own)
	}
	head = strings.Repeat("c", 40)
	req.State, req.Place, req.Description = "pending", adapter.PlaceApproval, "New work"
	report()
	if posts != 1 || changes != 2 {
		t.Fatalf("late update: %d posts, %d changes", posts, changes)
	}
	req.Commit = head
	report()
	if posts != 1 || changes != 3 || !strings.Contains(own.Body, head) {
		t.Fatal(posts, changes, own)
	}
	draft = true
	report()
	if strings.Contains(own.Body, "- [ ]") {
		t.Fatal("still actionable on draft", own)
	}
}

func TestLandingCommentEdits(t *testing.T) {
	head := strings.Repeat("b", 40)
	prompt := func(place string) string {
		return landingComment(adapter.StatusRequest{Commit: head, Place: place, Description: "test", URL: "https://trib.example.com"})
	}
	land, cancel := prompt(adapter.PlaceApproval), prompt(adapter.PlaceLine)
	tick := func(s string) string { return strings.Replace(s, "[ ]", "[x]", 1) }
	edit := func(who, body string, minute int) string {
		kind := "User"
		if who == "watcher" || who == "other-app" {
			kind = "Bot"
		}
		return fmt.Sprintf(`{"diff":%q,"editor":{"login":%q,"__typename":%q},"editedAt":"2026-12-28T10:%02d:00Z"}`, body, who, kind, minute)
	}
	offered := edit("watcher", land, 1)
	approved := edit("ann", tick(land), 2)
	queued := edit("watcher", cancel, 3)
	cancelled := edit("bo", tick(cancel), 4)
	for name, tc := range map[string]struct {
		revisions                                                   []string
		off, otherBot, newHead, slashCancel, submit, byAnn, stopped bool
	}{
		"author approves":             {revisions: []string{offered, approved}, submit: true, byAnn: true},
		"uppercase tick and CRLF":     {revisions: []string{offered, edit("ann", strings.ReplaceAll(strings.Replace(land, "[ ]", "[X]", 1), "\n", "\r\n"), 2)}, submit: true, byAnn: true},
		"progress preserves decision": {revisions: []string{offered, approved, queued}, submit: true, byAnn: true},
		"cancel":                      {revisions: []string{offered, approved, queued, cancelled}, byAnn: true, stopped: true},
		"later slash command":         {revisions: []string{offered, approved, queued}, byAnn: true, slashCancel: true, stopped: true},
		"cancel before push":          {revisions: []string{offered, approved, queued, cancelled}, newHead: true},
		"click before push":           {revisions: []string{offered, approved}, newHead: true},
		"disabled":                    {revisions: []string{offered, approved}, off: true},
		"other app":                   {revisions: []string{offered, approved}, otherBot: true},
		"bot tick":                    {revisions: []string{offered, edit("other-app", tick(land), 2)}},
		"reader":                      {revisions: []string{offered, edit("cy", tick(land), 2)}},
		"reader cannot cancel":        {revisions: []string{offered, approved, queued, edit("cy", tick(cancel), 4)}, submit: true, byAnn: true},
		"tampered prompt":             {revisions: []string{edit("bo", land, 1), approved}},
		"changed more than a tick":    {revisions: []string{offered, edit("ann", tick(land)+"!", 2)}},
		"no previous revision":        {revisions: []string{approved}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(github.CommentVariable, "watcher[bot]")
			t.Setenv(adapter.PrivatePrefix+"GITHUB_SUBMIT", "")
			data := maps.Clone(answers)
			sha := head
			if tc.newHead {
				sha = head[:39] + "a" // same abbreviated id
			}
			data["/pulls"] = strings.ReplaceAll(data["/pulls"], "c7", sha)
			data["/pulls/7/reviews"] = "[]"
			bot := "watcher[bot]"
			if tc.otherBot {
				bot = "other-app[bot]"
			}
			if tc.off {
				t.Setenv(github.CommentVariable, "")
			}
			comments := fmt.Sprintf(`{"node_id":"IC1","user":{"login":%q,"type":"Bot"},"body":%q}`, bot, land)
			if tc.slashCancel {
				comments += "," + says(4, "bo", "/trib cancel")
			}
			data["/issues/7/comments"] = "[" + comments + "]"
			slices.Reverse(tc.revisions)
			if !tc.off && !tc.otherBot {
				data["/graphql"] = `{"data":{"node":{"userContentEdits":{"nodes":[` + strings.Join(tc.revisions, ",") + `]}}}}`
			}
			repo := serve(t, data)
			for range 2 {
				result, err := answer(t.Context(), repo, adapter.PullsRequest{Target: "main", Branches: []string{"work"}})
				if err != nil || len(result.Pulls) != 1 {
					t.Fatal(result, err)
				}
				got := result.Pulls[0]
				if got.Submit != tc.submit || got.Cancelled.IsZero() == tc.stopped || (len(got.Reviews) > 0) != tc.byAnn {
					t.Fatal(got)
				}
				if tc.byAnn && (len(got.Reviews) != 1 || got.Reviews[0].By != "ann" || got.Reviews[0].Commit != head || !got.Again.Equal(time.Date(2026, 12, 28, 10, 2, 0, 0, time.UTC))) {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestCommentHistoryPages(t *testing.T) {
	head := strings.Repeat("a", 40)
	body := landingComment(adapter.StatusRequest{Place: adapter.PlaceApproval, Commit: head, Description: "test"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Variables struct{ ID, After string } }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || r.URL.Path != "/api/graphql" || request.Variables.ID != "IC1" {
			t.Error(err, r.URL, request)
		}
		if request.Variables.After == "" {
			fmt.Fprintf(w, `{"data":{"node":{"userContentEdits":{"nodes":[{"editor":{"login":"ann","__typename":"User"},"editedAt":"2026-12-28T10:02:00Z","diff":%q}],"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}}}`, strings.Replace(body, "[ ]", "[x]", 1))
		} else {
			fmt.Fprintf(w, `{"data":{"node":{"userContentEdits":{"nodes":[{"editor":{"login":"watcher","__typename":"Bot"},"diff":%q}]}}}}`, body)
		}
	}))
	defer srv.Close()
	got, err := clicks(t.Context(), github.Repo{API: srv.URL + "/api/v3/repos/o/r"}, comment{NodeID: "IC1"}, "watcher", head)
	if err != nil || len(got) != 1 || got[0].Body != "/trib land" {
		t.Fatal(got, err)
	}
	bad := serve(t, map[string]string{"/graphql": `{"errors":[{"message":"no access"}],"data":{"node":{"userContentEdits":{"nodes":[]}}}}`})
	if _, err := clicks(t.Context(), bad, comment{NodeID: "IC1"}, "watcher", head); err == nil {
		t.Fatal("accepted incomplete history")
	}
}
