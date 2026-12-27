package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapters/internal/github"
)

func TestObstacles(t *testing.T) {
	const (
		rules  = `[{"type": "deletion", "ruleset_id": 1}, {"type": "required_status_checks", "ruleset_id": 2}, {"type": "pull_request", "ruleset_id": 2}]`
		checks = `{"protection": {"required_status_checks": {"enforcement_level": "%s", "contexts": ["Build", "Test"]}}}`
	)
	for name, c := range map[string]struct {
		rules, bypass, branch, repo string
		want                        []string
	}{
		"nothing":          {`[]`, "", `{}`, `{}`, nil},
		"on the list":      {rules, "always", `{}`, `{}`, nil},
		"not on the list":  {rules, "never", `{}`, `{}`, []string{`refuses "main needs checks" on GitHub requires GitHub's own checks, a pull request`}},
		"only pulls":       {rules, "pull_requests_only", `{}`, `{}`, []string{"refuses"}},
		"it doesn't say":   {rules, "", `{}`, `{}`, []string{"refuses"}},
		"old protection":   {`[]`, "", fmt.Sprintf(checks, "non_admins"), `{}`, []string{"refuses (Build, Test)"}},
		"as administrator": {`[]`, "", fmt.Sprintf(checks, "non_admins"), `{"permissions": {"admin": true}}`, nil},
		"for all":          {`[]`, "", fmt.Sprintf(checks, "everyone"), `{"permissions": {"admin": true}}`, []string{"refuses"}},
		"auto-merge":       {`[]`, "", `{}`, `{"allow_auto_merge": true}`, []string{"auto-merge"}},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/rules/branches/main":
					fmt.Fprint(w, c.rules)
				case "/rulesets/2":
					fmt.Fprintf(w, `{"name": "main needs checks", "current_user_can_bypass": %q}`, c.bypass)
				case "/branches/main":
					fmt.Fprint(w, c.branch)
				case "/":
					fmt.Fprint(w, c.repo)
				default:
					t.Error("asked for", r.URL)
				}
			}))
			defer srv.Close()
			a, err := findObstacles(t.Context(), github.Repo{API: srv.URL, Web: "https://github.com/o/r"}, "main")
			if err != nil || a.Obstacles == nil || len(a.Obstacles) != len(c.want) {
				t.Fatalf("%+v, %v", a, err)
			}
			for i, want := range c.want {
				o := a.Obstacles[i]
				rest, refuses := strings.CutPrefix(want, "refuses")
				if o.Refuses != refuses || !strings.Contains(o.What, strings.TrimSpace(rest)) || !strings.HasPrefix(o.URL, "https://github.com/o/r/settings") {
					t.Errorf("%+v, want %s", o, want)
				}
			}
		})
	}
}
