package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

// Ask for the latest attempt only, so a rerun replaces the previous failure.
func workflowJobs(ctx context.Context, r github.Repo, id int64) []adapter.DeployJob {
	if id == 0 || ctx.Err() != nil {
		return nil
	}
	var response struct {
		Jobs []struct {
			Name, Status, Conclusion string
			URL                      string    `json:"html_url"`
			Started                  time.Time `json:"started_at"`
			Ended                    time.Time `json:"completed_at"`
			Steps                    []struct{ Name, Status, Conclusion string }
		}
	}
	path := fmt.Sprintf("/actions/runs/%d/jobs?filter=latest&per_page=100", id)
	if err := r.Get(ctx, path, &response); err != nil {
		return nil
	}
	var jobs []adapter.DeployJob
	for _, j := range response.Jobs {
		job := adapter.DeployJob{Worker: "github", Name: j.Name, State: "queued", URL: j.URL, Started: j.Started, Ended: j.Ended}
		switch j.Status {
		case "in_progress":
			job.State = "running"
		case "completed":
			switch j.Conclusion {
			case "success":
				job.State = "passed"
			case "skipped", "neutral":
				job.State = "skipped"
			default:
				job.State = "failed"
			}
		}
		for _, step := range j.Steps {
			if job.State == "running" && step.Status == "in_progress" || job.State == "failed" && step.Conclusion == j.Conclusion {
				job.Step = step.Name
				break
			}
		}
		jobs = append(jobs, job)
	}
	return jobs
}

func describe(j adapter.DeployJob) string {
	if j.Step == "" {
		return j.Name
	}
	return j.Name + " / " + j.Step
}

func describeJobs(jobs []adapter.DeployJob) string {
	var active []string
	passed := 0
	for _, j := range jobs {
		switch j.State {
		case "passed":
			passed++
		case "running", "queued", "failed":
			active = append(active, j.State+" "+describe(j))
		}
	}
	if len(active) == 0 {
		return ""
	}
	// GitHub can add jobs as dependencies finish, so there is no fixed total.
	if passed > 0 {
		active = append(active, fmt.Sprintf("%d passed", passed))
	}
	return strings.Join(active, " · ")
}
