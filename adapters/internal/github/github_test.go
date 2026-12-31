package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenPullsReadsEveryPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"message": "Bad credentials"}`)
			return
		}
		if r.URL.Query().Get("state") != "open" {
			t.Errorf("missing state in %s", r.URL)
		}
		n := perPage
		if r.URL.Query().Get("page") == "2" {
			n = 1
		}
		fmt.Fprint(w, "["+strings.TrimSuffix(strings.Repeat("{},", n), ",")+"]")
	}))
	defer srv.Close()
	pulls, err := (Repo{API: srv.URL, Token: "secret"}).OpenPulls(context.Background())
	if err != nil || len(pulls) != perPage+1 {
		t.Errorf("got %d, %v", len(pulls), err)
	}
	if _, err := (Repo{API: srv.URL, Token: ""}).OpenPulls(context.Background()); err == nil || !strings.Contains(err.Error(), "Bad credentials") {
		t.Errorf("err = %v", err)
	}
}

func TestListsRequireAnArrayOnEveryPage(t *testing.T) {
	for _, invalid := range []string{"", "null", "{}"} {
		t.Run(fmt.Sprintf("body %q", invalid), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("page") == "1" {
					fmt.Fprint(w, "["+strings.Repeat("{},", perPage-1)+"{}]")
					return
				}
				fmt.Fprint(w, invalid)
			}))
			defer srv.Close()
			if pulls, err := (Repo{API: srv.URL}).OpenPulls(t.Context()); err == nil {
				t.Fatalf("incomplete open pull list accepted with %d entries", len(pulls))
			}
		})
	}
}

func TestMutationMayHaveNoResponseBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	repo := Repo{API: srv.URL}
	if err := repo.Send(t.Context(), http.MethodDelete, "/resource", nil, nil); err != nil {
		t.Fatal(err)
	}
	var answer struct{ ID int }
	if err := repo.Send(t.Context(), http.MethodPost, "/resource", nil, &answer); err == nil {
		t.Fatal("accepted a missing JSON answer")
	}
}

func TestFindingTheRepository(t *testing.T) {
	for remote, want := range map[string]string{
		"https://github.com/o/r.git":           "https://api.github.com/repos/o/r",
		"https://user:pass@github.com/o/r":     "https://api.github.com/repos/o/r",
		"git@github.com:o/r.git":               "https://api.github.com/repos/o/r",
		"ssh://git@ssh.github.com:443/o/r.git": "https://api.github.com/repos/o/r",
		"https://github.example.com/o/r.git":   "https://github.example.com/api/v3/repos/o/r",
		"octo@octo.ghe.com:o/r.git":            "https://api.octo.ghe.com/repos/o/r",
		"git@GitHub.example.com:o/r.git":       "https://github.example.com/api/v3/repos/o/r",
		"/srv/git/r.git":                       "",
		"https://gitlab.example.com/a/b/c.git": "",
	} {
		repo, err := parseRemote(remote)
		got := ""
		if err == nil {
			got, _, err = addresses(repo)
		}
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%s: got %q, %v, want %q", remote, got, err, want)
		}
	}
	if got, web, err := addresses("o/r"); err != nil || got != "https://api.github.com/repos/o/r" || web != "https://github.com/o/r" {
		t.Errorf("GH_REPO: %q, %q, %v", got, web, err)
	}
	if _, web, err := addresses("github.example.com/o/r"); err != nil || web != "https://github.example.com/o/r" {
		t.Errorf("a server of its own: %q, %v", web, err)
	}
}

func TestInstallationRepositoriesReadsEveryPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/installation/repositories" || r.URL.Query().Get("per_page") != "100" {
			t.Errorf("unexpected URL %s", r.URL)
		}
		switch r.URL.Query().Get("page") {
		case "1":
			fmt.Fprint(w, `{"repositories":[`+strings.Repeat("{},", perPage-1)+`{"archived":true}]}`)
		case "2":
			fmt.Fprint(w, `{"repositories":[{"full_name":"org/repo","clone_url":"https://example.org/repo"}]}`)
		default:
			http.Error(w, "unexpected page", 400)
		}
	}))
	defer srv.Close()
	repos, err := (Repo{API: srv.URL}).InstallationRepositories(t.Context())
	if err != nil || len(repos) != perPage+1 || !repos[perPage-1].Archived || repos[perPage].FullName != "org/repo" || repos[perPage].CloneURL != "https://example.org/repo" {
		t.Fatalf("got %d repositories, %v", len(repos), err)
	}
}

func TestMissingInstallationToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/app/installations/23/access_tokens" {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		fmt.Fprint(w, "{}")
	}))
	defer srv.Close()
	r := Repo{API: srv.URL, Token: "signed"}
	if _, err := r.IssueToken(t.Context(), 23, TokenScope{Permissions: map[string]string{"metadata": "read"}}); err == nil {
		t.Fatal("accepted an empty token")
	}
}
