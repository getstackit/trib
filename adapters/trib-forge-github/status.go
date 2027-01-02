package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

func status(ctx context.Context, req adapter.StatusRequest) (adapter.StatusAnswer, error) {
	repo, err := github.Open(ctx, req.Remote)
	if err == nil {
		err = tell(ctx, repo, req)
	}
	return adapter.StatusAnswer{Sent: err == nil}, err
}

var commitID = regexp.MustCompile("^([a-f0-9]{40}|[a-f0-9]{64})$")

// tell shows how a commit is doing as a check, which only GitHub Apps may write. With another
// login it is a commit status, which has one line and no way to say that nothing is going on.
func tell(ctx context.Context, repo github.Repo, req adapter.StatusRequest) error {
	if !commitID.MatchString(req.Commit) {
		return errors.New("status needs a full commit ID")
	}
	err := sendCheck(ctx, repo, req)
	if app := commentApp(); err == nil && app != "" && req.Number > 0 && req.State != "error" {
		return postProgress(ctx, repo, req, app)
	}
	if !errors.Is(err, github.ErrForbidden) {
		return err
	}
	if err := sendStatus(ctx, repo, req); errors.Is(err, github.ErrForbidden) {
		return fmt.Errorf("this login may write neither checks nor commit statuses, so give the GitHub App read and write access to checks: %w", err)
	} else if err != nil {
		return err
	}
	return nil
}

func sendStatus(ctx context.Context, repo github.Repo, req adapter.StatusRequest) error {
	data := map[string]string{"context": "TRIB / " + req.Target, "state": req.State, "target_url": req.URL, "description": req.Description}
	return repo.Send(ctx, http.MethodPost, "/statuses/"+req.Commit, data, nil)
}

// checkName is what the check is called on a pull request.
const checkName = "trib"

// check is a check run. See https://docs.github.com/en/rest/checks/runs.
type check struct {
	ID         int64  `json:"id,omitempty"`
	Name       string `json:"name"`
	Head       string `json:"head_sha,omitempty"`
	URL        string `json:"details_url"`
	External   string `json:"external_id"` // tells ours from another app's check with the same name
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	Output     struct {
		Title   string `json:"title"`
		Summary string `json:"summary"`
	} `json:"output"`
}

// checkOf returns the check that says the same as a request.
func checkOf(req adapter.StatusRequest) (c check) {
	c = check{Name: checkName, Head: req.Commit, URL: req.URL, External: "trib:" + req.Target, Status: "queued"}
	switch {
	case req.State == "success":
		c.Status, c.Conclusion = "completed", "success"
	case req.State == "failure":
		c.Status, c.Conclusion = "completed", "failure"
	case req.State == "error":
		c.Status, c.Conclusion = "completed", "cancelled"
	case req.Place == adapter.PlaceChecks:
		c.Status = "in_progress"
	}
	c.Output.Title = req.Description
	about := []string{}
	if req.Details != "" {
		about = append(about, plain(req.Details))
	}
	if can := canAsk[req.Place]; can != "" {
		about = append(about, can)
	}
	c.Output.Summary = strings.Join(append(about, "[Open trib]("+req.URL+")"), "\n\n")
	return c
}

// canAsk says what people can write on a pull request at each place.
var canAsk = map[string]string{
	adapter.PlaceOutside:  "Comment `/trib land` to approve these commits and queue them.",
	adapter.PlaceApproval: "Comment `/trib land` to approve these commits and queue them.",
	adapter.PlaceLine:     "Comment `/trib cancel` to take it out of the queue.",
	adapter.PlaceChecks:   "Comment `/trib cancel` to take it out of the queue.",
	adapter.PlaceBack:     "Comment `/trib retry` to queue the same commits again.",
}

// plain keeps GitHub from reading text as anything else, such as names in it as people to notify.
// Its longest summary has 65,535 letters.
func plain(text string) string {
	const most = 60_000
	if len(text) > most {
		text = strings.ToValidUTF8(text[:most], "") + "\n…"
	}
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + "text\n" + text + "\n" + fence
}

// sendCheck changes the check that a commit has, or makes one. What is over can't go on, so if
// the work is tried again it gets a new one, and GitHub shows the newest.
func sendCheck(ctx context.Context, repo github.Repo, req adapter.StatusRequest) error {
	want := checkOf(req)
	var there struct {
		Runs []check `json:"check_runs"`
	}
	if err := repo.Get(ctx, "/commits/"+req.Commit+"/check-runs?per_page=100&check_name="+url.QueryEscape(checkName), &there); err != nil {
		return err
	}
	var last check
	for _, c := range there.Runs {
		if c.External == want.External && c.ID > last.ID {
			last = c
		}
	}
	if last.ID != 0 && last.Status == want.Status && last.Conclusion == want.Conclusion && last.Output == want.Output {
		return nil // from before the watcher started again
	}
	if last.ID == 0 || last.Status == "completed" {
		return repo.Send(ctx, http.MethodPost, "/check-runs", want, nil)
	}
	want.Head = "" // that can't change
	return repo.Send(ctx, http.MethodPatch, fmt.Sprint("/check-runs/", last.ID), want, nil)
}
