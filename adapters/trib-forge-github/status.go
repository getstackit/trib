package main

import (
	"context"
	"errors"
	"net/http"
	"regexp"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

func status(ctx context.Context, req adapter.StatusRequest) (adapter.StatusAnswer, error) {
	repo, err := github.Open(ctx, req.Remote)
	if err == nil {
		err = sendStatus(ctx, repo, req)
	}
	return adapter.StatusAnswer{Sent: err == nil}, err
}

var commitID = regexp.MustCompile("^([a-f0-9]{40}|[a-f0-9]{64})$")

func sendStatus(ctx context.Context, repo github.Repo, req adapter.StatusRequest) error {
	if !commitID.MatchString(req.Commit) {
		return errors.New("status needs a full commit ID")
	}
	data := map[string]string{"context": "TRIB / " + req.Target, "state": req.State, "target_url": req.URL, "description": req.Description}
	return repo.Send(ctx, http.MethodPost, "/statuses/"+req.Commit, data, nil)
}
