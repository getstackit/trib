package main

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

func obstacles(ctx context.Context, req adapter.ObstaclesRequest) (adapter.ObstaclesAnswer, error) {
	repo, err := github.Open(ctx, req.Remote)
	if err != nil {
		return adapter.ObstaclesAnswer{}, err
	}
	return findObstacles(ctx, repo, req.Target)
}

// refusing are the rules that a push of commits which trib merged and checked can't meet. See
// https://docs.github.com/en/rest/repos/rules.
var refusing = map[string]string{
	"pull_request":            "a pull request",
	"required_status_checks":  "GitHub's own checks",
	"merge_queue":             "GitHub's merge queue",
	"update":                  "permission to push",
	"required_signatures":     "signed commits",
	"required_linear_history": "a history without merges",
	"required_deployments":    "deployments",
	"workflows":               "workflows",
	"code_scanning":           "code scanning",
}

func findObstacles(ctx context.Context, repo github.Repo, target string) (a adapter.ObstaclesAnswer, err error) {
	a.Obstacles = []adapter.Obstacle{}
	type rule struct {
		Type    string
		Ruleset int `json:"ruleset_id"`
	}
	rules, err := github.List[rule](ctx, repo, "/rules/branches/"+url.PathEscape(target))
	if err != nil {
		return a, err
	}
	var order []int
	wants := map[int][]string{}
	for _, r := range rules {
		if what := refusing[r.Type]; what != "" {
			if wants[r.Ruleset] == nil {
				order = append(order, r.Ruleset)
			}
			wants[r.Ruleset] = append(wants[r.Ruleset], what)
		}
	}
	for _, id := range order {
		var set struct {
			Name   string
			Bypass string `json:"current_user_can_bypass"`
		}
		if err := repo.Get(ctx, fmt.Sprintf("/rulesets/%d", id), &set); err != nil {
			return a, err
		}
		if set.Bypass == "always" || set.Bypass == "exempt" {
			continue
		}
		slices.Sort(wants[id])
		a.Obstacles = append(a.Obstacles, adapter.Obstacle{
			What:    fmt.Sprintf("the ruleset %q on GitHub requires %s for %s. Put the login that trib has on its bypass list", set.Name, strings.Join(slices.Compact(wants[id]), ", "), target),
			URL:     fmt.Sprintf("%s/settings/rules/%d", repo.Web, id),
			Refuses: true,
		})
	}

	// Branch protection is older than rulesets. Only administrators can read all of it, but
	// this much is in the branch.
	var branch struct {
		Protection struct {
			Checks struct {
				Level    string `json:"enforcement_level"`
				Contexts []string
			} `json:"required_status_checks"`
		}
	}
	if err := repo.Get(ctx, "/branches/"+url.PathEscape(target), &branch); err != nil {
		return a, err
	}
	var about struct {
		AutoMerge   bool `json:"allow_auto_merge"`
		Permissions struct{ Admin bool }
	}
	if err := repo.Get(ctx, "", &about); err != nil {
		return a, err
	}
	checks := branch.Protection.Checks
	if len(checks.Contexts) > 0 && (checks.Level == "everyone" || checks.Level == "non_admins" && !about.Permissions.Admin) {
		a.Obstacles = append(a.Obstacles, adapter.Obstacle{
			What:    fmt.Sprintf("the branch protection of %s on GitHub requires its own checks (%s), which never ran on what trib lands. Convert it to a ruleset, and put the login that trib has on its bypass list", target, strings.Join(checks.Contexts, ", ")),
			URL:     cmp.Or(repo.Web, "https://github.com") + "/settings/branches",
			Refuses: true,
		})
	}
	if about.AutoMerge {
		a.Obstacles = append(a.Obstacles, adapter.Obstacle{
			What: "auto-merge is allowed on GitHub, so pull requests can land without trib. Turn it off under Pull Requests",
			URL:  repo.Web + "/settings",
		})
	}
	return a, nil
}
