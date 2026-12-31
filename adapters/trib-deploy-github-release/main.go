// Command trib-deploy-github-release releases a commit on GitHub, for trib promote. It makes
// the tag of the version that was asked for, and waits until a workflow of the repository
// has made the release for that tag.
//
// It uses the login of trib-forge-github, which needs to write contents. If that can read
// actions too, a workflow that fails ends the promotion at once.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

const remote = "origin"

// version keeps a release away from every other tag, such as trib's own.
var version = regexp.MustCompile(`^v?\d+\.\d+\.\d+([-+][0-9A-Za-z.+-]+)?$`)

func main() {
	adapter.DeployWithRunning(func(ctx context.Context, req adapter.DeployRequest) (adapter.DeployAnswer, error) {
		r, err := github.Open(ctx, remote)
		if err != nil {
			return adapter.DeployAnswer{}, err
		}
		return deploy(ctx, r, req)
	}, func(ctx context.Context, _ adapter.RunningRequest) (adapter.RunningAnswer, error) {
		r, err := github.Open(ctx, remote)
		if err != nil {
			return adapter.RunningAnswer{}, err
		}
		return running(ctx, r)
	})
}

type object struct {
	SHA  string `json:"sha"`
	Type string `json:"type"`
}

type release struct {
	Tag     string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Draft   bool
}

func failed(format string, args ...any) (adapter.DeployAnswer, error) {
	return adapter.DeployAnswer{State: adapter.Failed, Why: fmt.Sprintf(format, args...)}, nil
}

// deploy is asked again and again until it is done, so it only does what is still missing.
func deploy(ctx context.Context, r github.Repo, req adapter.DeployRequest) (a adapter.DeployAnswer, err error) {
	tag := strings.TrimSpace(req.With["version"])
	value, stable := req.With["stable_version"]
	if stable {
		tag = "v" + strings.TrimPrefix(strings.TrimSpace(value), "v")
		if !semver.IsValid(tag) || semver.Canonical(tag) != tag || semver.Prerelease(tag) != "" || strings.Count(tag, ".") != 2 {
			return failed("enter a stable version such as 1.4.0 or v1.4.0")
		}
	}
	switch {
	case tag == "":
		return failed("it needs a version: add asks: [version] to the stage in trib.yaml")
	case !version.MatchString(tag):
		return failed("%q isn't a version such as v1.4.0", tag)
	}
	commit, err := tagged(ctx, r, tag)
	switch {
	case errors.Is(err, github.ErrNotFound):
		if stable {
			var last release
			if err := r.Get(ctx, "/releases/latest", &last); err == nil {
				previous := "v" + strings.TrimPrefix(last.Tag, "v")
				if !semver.IsValid(previous) {
					return failed("the latest release %q has no comparable version", last.Tag)
				}
				if semver.Compare(tag, previous) <= 0 {
					return failed("%s must be newer than %s", tag, last.Tag)
				}
			} else if !errors.Is(err, github.ErrNotFound) {
				return a, err
			}
			// The release can be public while its distribution jobs are still running.
			// Verify access before making an irreversible tag.
			if err := r.Get(ctx, "/actions/runs?per_page=1", nil); err != nil {
				if errors.Is(err, github.ErrForbidden) || errors.Is(err, github.ErrNotFound) {
					return failed("stable releases need read access to GitHub Actions")
				}
				return a, err
			}
		}
		if err := makeTag(ctx, r, tag, req.Commit); err != nil {
			return a, fmt.Errorf("making the tag %s: %w", tag, err)
		}
	case err != nil:
		return a, err
	case commit != req.Commit:
		return failed("%s is already there, for %.8s", tag, commit)
	}
	a = adapter.DeployAnswer{State: adapter.Deploying, Why: "waiting for the release of " + tag}
	busy, known, err := workflows(ctx, r, tag, req.Commit, &a)
	if err != nil || a.State == adapter.Failed || busy {
		return a, err
	}
	if stable && !known {
		a.Why = "waiting for the workflow for " + tag + " (needs Actions read access)"
		return a, nil
	}
	var made release
	err = r.Get(ctx, "/releases/tags/"+url.PathEscape(tag), &made)
	if errors.Is(err, github.ErrNotFound) || err == nil && made.Draft {
		if known {
			a.State, a.Why = adapter.Failed, "the workflows for "+tag+" ended, but none of them made a release"
		}
		return a, nil
	}
	if err != nil {
		return a, err
	}
	return adapter.DeployAnswer{State: adapter.Deployed, URL: made.HTMLURL, Jobs: a.Jobs}, nil
}

// tagged says which commit a tag is for.
func tagged(ctx context.Context, r github.Repo, tag string) (string, error) {
	var ref struct{ Object object }
	if err := r.Get(ctx, "/git/ref/tags/"+url.PathEscape(tag), &ref); err != nil {
		return "", err
	}
	if ref.Object.Type != "tag" {
		return ref.Object.SHA, nil
	}
	var own struct{ Object object }
	err := r.Get(ctx, "/git/tags/"+ref.Object.SHA, &own)
	return own.Object.SHA, err
}

func makeTag(ctx context.Context, r github.Repo, tag, commit string) error {
	var made object
	if err := r.Send(ctx, http.MethodPost, "/git/tags", map[string]string{"tag": tag, "message": tag, "object": commit, "type": "commit"}, &made); err != nil {
		return err
	}
	return r.Send(ctx, http.MethodPost, "/git/refs", map[string]string{"ref": "refs/tags/" + tag, "sha": made.SHA}, nil)
}

// workflows says whether one still runs for a tag, and whether any did. It writes down where to
// follow it, and if one failed. Without the access to see them, nothing is known.
func workflows(ctx context.Context, r github.Repo, tag, commit string, a *adapter.DeployAnswer) (busy, known bool, err error) {
	var all struct {
		Runs []struct {
			ID                       int64
			Name, Status, Conclusion string
			Head                     string `json:"head_sha"`
			HTMLURL                  string `json:"html_url"`
		} `json:"workflow_runs"`
	}
	err = r.Get(ctx, "/actions/runs?event=push&per_page=100&branch="+url.QueryEscape(tag)+"&head_sha="+url.QueryEscape(commit), &all)
	if errors.Is(err, github.ErrForbidden) || errors.Is(err, github.ErrNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	// Each run's jobs are advisory. A slow or inaccessible job list must
	// never decide the promotion, even after the release has been published.
	details, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, run := range all.Runs {
		if run.Head != commit {
			continue
		}
		known = true
		jobs := workflowJobs(details, r, run.ID)
		a.Jobs = append(a.Jobs, jobs...)
		switch {
		case run.Status != "completed":
			busy, a.Why, a.URL = true, tag+" · "+run.Name+" "+strings.ReplaceAll(run.Status, "_", " "), run.HTMLURL
		case run.Conclusion != "success" && run.Conclusion != "skipped" && run.Conclusion != "neutral":
			a.State, a.URL = adapter.Failed, run.HTMLURL
			where := run.Name
			for _, job := range jobs {
				if job.State == "failed" {
					where = describe(job)
					break
				}
			}
			a.Why = fmt.Sprintf("%s ended with %s for %s. Run it again on GitHub and then promote again, or fix it and take the next version", where, run.Conclusion, tag)
			return false, true, nil
		}
	}
	if busy {
		if progress := describeJobs(a.Jobs); progress != "" {
			a.Why = tag + " · " + progress
		}
	}
	return busy, known, nil
}

func running(ctx context.Context, r github.Repo) (a adapter.RunningAnswer, err error) {
	var last release
	if err := r.Get(ctx, "/releases/latest", &last); errors.Is(err, github.ErrNotFound) {
		return a, nil // nothing was released yet
	} else if err != nil {
		return a, err
	}
	commit, err := tagged(ctx, r, last.Tag)
	if err != nil {
		return a, fmt.Errorf("finding the tag %s: %w", last.Tag, err)
	}
	a.Services = []adapter.Service{{Name: "the latest release", Commit: commit}}
	return a, nil
}
