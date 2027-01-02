package main

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

// answers has the fields of GitHub's own answers that matter.
var answers = map[string]string{
	"/pulls": `[
  {"number": 9, "title": "Fork", "head": {"ref": "work", "repo": {"full_name": "someone/fork"}}, "base": {"ref": "main", "repo": {"full_name": "o/r"}}},
  {"number": 8, "title": "Elsewhere", "head": {"ref": "work", "repo": {"full_name": "o/r"}}, "base": {"ref": "release", "repo": {"full_name": "o/r"}}},
  {"number": 7, "title": "Work", "html_url": "https://github.com/o/r/pull/7", "user": {"login": "ann", "type": "User"},
   "head": {"ref": "work", "sha":"c7", "repo": {"full_name": "o/r"}}, "base": {"ref": "main", "repo": {"full_name": "o/r"}}},
  {"number": 6, "title": "Mine", "draft": true, "user": {"login": "ann", "type": "User"},
   "head": {"ref": "mine", "sha":"c5", "repo": {"full_name": "o/r"}}, "base": {"ref": "work", "repo": {"full_name": "o/r"}}}
]`,
	"/pulls/7/reviews": `[
  {"user": {"login": "bo", "type": "User"}, "state": "CHANGES_REQUESTED", "commit_id": "c1"},
  {"user": {"login": "cy", "type": "User"}, "state": "APPROVED", "commit_id": "c1"},
  {"user": {"login": "di", "type": "User"}, "state": "DISMISSED", "commit_id": "c1"},
  {"user": {"login": "bo", "type": "User"}, "state": "APPROVED", "commit_id": "c2"},
  {"user": {"login": "bo", "type": "User"}, "state": "COMMENTED", "body": "nice", "commit_id": "c3"},
  {"user": {"login": "bo", "type": "User"}, "state": "PENDING", "commit_id": "c3"},
  {"user": {"login": "robot[bot]", "type": "Bot"}, "state": "APPROVED", "commit_id": "c3"},
  {"user": null, "state": "APPROVED", "commit_id": "c3"}
]`,
	"/pulls/6/reviews": `[
  {"user": {"login": "bo", "type": "User"}, "state": "COMMENTED", "body": "not approved yet", "commit_id": "c4"},
  {"user": {"login": "ann", "type": "User"}, "state": "COMMENTED", "body": "/approve\nthanks", "commit_id": "c5"}
]`,
	"/issues/6/comments": `[]`,
	"/issues/7/comments": `[
  {"user": {"login": "robot[bot]", "type": "Bot"}, "body": "approved", "created_at": "2026-12-23T21:58:13Z"},
  {"user": {"login": "ann", "type": "User"}, "body": "Approved.", "created_at": "2026-12-23T21:58:13Z"},
  {"user": {"login": "ann", "type": "User"}, "body": "that was quick", "created_at": "2026-12-23T21:59:13Z"}
]`,
	"/collaborators/ann/permission": `{"permission": "admin"}`,
	"/collaborators/bo/permission":  `{"permission": "write"}`,
	"/collaborators/cy/permission":  `{"permission": "read"}`,
}

func serve(t *testing.T, answers map[string]string) github.Repo {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a, ok := answers[r.URL.Path]; ok {
			fmt.Fprint(w, a)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message": "Not Found"}`)
	}))
	t.Cleanup(srv.Close)
	return github.Repo{API: srv.URL}
}

func TestPulls(t *testing.T) {
	got, err := answer(context.Background(), serve(t, answers), adapter.PullsRequest{Target: "main", Branches: []string{"mine", "none", "work"}})
	if err != nil {
		t.Fatal(err)
	}
	want := adapter.PullsAnswer{Pulls: []adapter.Pull{
		{Head: "c5", Branch: "mine", Into: "work", Number: 6, Title: "Mine", Author: "ann", Draft: true, Reviews: []adapter.Review{{By: "ann", Says: "approved", Commit: "c5"}}},
		{Head: "c7", Branch: "work", Into: "main", Number: 7, Title: "Work", URL: "https://github.com/o/r/pull/7", Author: "ann", Reviews: []adapter.Review{
			{By: "bo", Says: "approved", Commit: "c2"}, {By: "ann", Says: "approved", Time: time.Date(2026, 12, 23, 21, 58, 13, 0, time.UTC)}}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestClosedPulls(t *testing.T) {
	const end = `"head": {"ref": "work", "sha": "%s", "repo": {"full_name": "o/r"}}, "base": {"ref": "main", "repo": {"full_name": "o/r"}}, "closed_at": "2026-12-24T02:47:38Z", "merged_at": %s`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != "closed" {
			fmt.Fprint(w, "[]")
			return
		}
		fmt.Fprintf(w, `[{"number": 3, `+end+`}, {"number": 5, `+end+`}]`, "c3", "null", "c5", `"2026-12-24T02:47:38Z"`)
	}))
	defer srv.Close()
	got, err := answer(context.Background(), github.Repo{API: srv.URL}, adapter.PullsRequest{Target: "main", Branches: []string{"none", "work"}})
	want := []adapter.Pull{{Head: "c5", Branch: "work", Into: "main", Number: 5, Ended: time.Date(2026, 12, 24, 2, 47, 38, 0, time.UTC), Merged: true}}
	if err != nil || !reflect.DeepEqual(got.Closed, want) {
		t.Errorf("got %+v, %v", got.Closed, err)
	}
}

func TestClosedPullsFindsAnOlderBranch(t *testing.T) {
	branch := "fix/work+more"
	row := func(number int, branch, repo string) string {
		return fmt.Sprintf(`{"number":%d,"head":{"ref":%q,"sha":"closed","repo":{"full_name":%q}},"base":{"ref":"main","repo":{"full_name":"org/repo"}},"closed_at":"2026-12-01T00:00:00Z"}`, number, branch, repo)
	}
	recent := []string{row(1000, "recent", "org/repo")}
	for i := 999; len(recent) < 100; i-- {
		recent = append(recent, row(i, fmt.Sprintf("other-%d", i), "org/repo"))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("state") == "open" {
			fmt.Fprint(w, "[]")
			return
		}
		switch query.Get("head") {
		case "":
			if query.Get("sort") != "created" || query.Get("direction") != "desc" {
				t.Errorf("unexpected order for %s", r.URL)
			}
			fmt.Fprint(w, "["+strings.Join(recent, ",")+"]")
		case "org:" + branch:
			fmt.Fprint(w, "["+row(3, branch, "org/fork")+","+row(2, branch, "org/repo")+","+row(1, branch, "org/repo")+"]")
		default:
			t.Errorf("unexpected extra lookup for %s", r.URL)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	got, err := answer(t.Context(), github.Repo{API: srv.URL, Web: "https://github.com/org/repo"}, adapter.PullsRequest{Target: "main", Branches: []string{branch, "recent"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Closed) != 2 || got.Closed[0].Head != "closed" || got.Closed[0].Number != 2 || got.Closed[1].Number != 1000 {
		t.Fatalf("missing latest closed pull requests: %+v", got.Closed)
	}
}

func TestMissingPullListIsAnError(t *testing.T) {
	for _, body := range []string{"", "null"} {
		repo := serve(t, map[string]string{"/pulls": body})
		got, err := answer(t.Context(), repo, adapter.PullsRequest{Target: "main", Branches: []string{"work"}})
		if err == nil {
			t.Errorf("accepted %q as a complete pull list: %+v", body, got)
		}
	}
}

func TestWhereCommitsAre(t *testing.T) {
	repo := serve(t, answers)
	repo.Web = "https://github.com/o/r"
	got, err := answer(t.Context(), repo, adapter.PullsRequest{Target: "main", Branches: []string{"work"}})
	if got.NewPullURL != "https://github.com/o/r/compare/main...{branch}?expand=1&title={title}" {
		t.Errorf("unexpected pull request form %q", got.NewPullURL)
	}
	if want := "https://github.com/o/r/commit/{commit}"; err != nil || got.CommitURL != want {
		t.Errorf("got %q, %v, want %q", got.CommitURL, err, want)
	}
}

// Not knowing the reviews isn't the same as there being none.
func TestMissingReviewsAreAnError(t *testing.T) {
	repo := serve(t, map[string]string{"/pulls": answers["/pulls"]})
	if got, err := answer(context.Background(), repo, adapter.PullsRequest{Target: "main", Branches: []string{"work"}}); err == nil {
		t.Errorf("got %+v", got)
	}
}

func TestApproves(t *testing.T) {
	for text, want := range map[string]bool{
		"/approve": true, "/approve\nthanks": true, "/Approved": true, "approve": true, "Approved!\r\n": true, " approved ": true,
		"": false, "not approved yet": false, "approved once the tests pass": false, "approved?": false,
		"> approved\n\nwhy?": false, "please /approve": false, "/approver": false, "unapproved": false, "disapprove": false,
		"<!--\n/approve\n-->": false, "    /approve": false, "\tapproved": false,
	} {
		if got := approves(text); got != want {
			t.Errorf("%q: got %v", text, got)
		}
	}
}

// An approval or label on a fork must never submit a branch, even one that
// shares a name with a branch in this repository.
func TestForksStayOutOfTheQueue(t *testing.T) {
	for _, source := range []struct{ head, base string }{
		{`{"full_name":"someone/fork"}`, `{"full_name":"o/r"}`},
		{"null", `{"full_name":"o/r"}`},
		{"{}", "{}"},
	} {
		data := maps.Clone(answers)
		data["/pulls"] = fmt.Sprintf(`[{"number":7,"labels":[{"name":"trib:land"}],
   "head":{"ref":"work","sha":"c7","repo":%s},"base":{"ref":"main","repo":%s}}]`, source.head, source.base)
		data["/pulls/7/reviews"] = `[{"user":{"login":"bo","type":"User"},"state":"APPROVED","body":"/trib land","commit_id":"c7"}]`
		repo := serve(t, data)
		for _, mode := range []string{"", "label", "approved"} {
			t.Setenv(adapter.PrivatePrefix+"GITHUB_SUBMIT", mode)
			got, err := answer(t.Context(), repo, adapter.PullsRequest{Target: "main", Branches: []string{"work"}})
			if err != nil || len(got.Pulls) != 0 || len(got.Closed) != 0 {
				t.Errorf("source %+v, mode %q: got %+v, %v", source, mode, got, err)
			}
		}
	}
}

func TestSelectSameRepositoryPull(t *testing.T) {
	data := maps.Clone(answers)
	data["/pulls"] = strings.Replace(data["/pulls"], "\"Work\"", "\"Work\", \"labels\":[{\"name\":\"trib:land\"}]", 1)
	repo := serve(t, data)
	for _, tc := range []struct {
		mode     string
		selected bool
	}{{"", false}, {"label", true}, {"approved", true}, {"unknown", false}} {
		t.Setenv(adapter.PrivatePrefix+"GITHUB_SUBMIT", tc.mode)
		got, err := answer(t.Context(), repo, adapter.PullsRequest{Target: "main", Branches: []string{"work"}})
		if err != nil || len(got.Pulls) != 1 || got.Pulls[0].Number != 7 || got.Pulls[0].Submit != tc.selected {
			t.Fatal(tc.mode, got, err)
		}
	}
	t.Setenv(adapter.PrivatePrefix+"GITHUB_SUBMIT", "label")
	got, err := answer(t.Context(), serve(t, answers), adapter.PullsRequest{Target: "main", Branches: []string{"work"}})
	if err != nil || got.Pulls[0].Submit {
		t.Fatal(got, err)
	}
}
