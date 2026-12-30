package engine

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

func TestDeploymentObservation(t *testing.T) {
	offline := errors.New("offline")
	done := adapter.DeployAnswer{State: adapter.Deployed, Why: "ready", URL: "build"}
	at := time.Unix(123, 0).UTC()
	for _, tc := range []struct {
		name        string
		started     bool
		observation deploymentObservation
		state       PromotionState
		why         string
	}{
		{"silence at limit", false, deploymentObservation{deployErr: offline, waited: silentLimit}, PromotionStateDeploying, "offline"},
		{"silence past limit", false, deploymentObservation{deployErr: offline, waited: silentLimit + 1}, PromotionStateFailed, "offline"},
		{"already started", true, deploymentObservation{deployErr: offline, waited: deployLimit}, PromotionStateDeploying, "offline"},
		{"deployment timed out", true, deploymentObservation{deployErr: offline, waited: deployLimit + 1}, PromotionStateFailed, "it took more than 30m0s: offline"},
		{"no detail", false, deploymentObservation{answer: adapter.DeployAnswer{State: adapter.Deploying}, waited: deployLimit + 1}, PromotionStateFailed, "it took more than 30m0s"},
		{"adapter failed", false, deploymentObservation{answer: adapter.DeployAnswer{State: adapter.Failed, Why: "build failed"}, waited: deployLimit + 1}, PromotionStateFailed, "build failed"},
		{"unverified", false, deploymentObservation{answer: done, runningErr: offline}, PromotionStateDeploying, "offline"},
		{"mismatch", false, deploymentObservation{adapter: "test", answer: done, running: "old"}, PromotionStateDeploying, "test says it is there, but the environment says that it runs old"},
		{"confirmed even after deadline", false, deploymentObservation{answer: done, running: "new", waited: deployLimit + 1}, PromotionStateDone, "ready"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := Promotion{Commit: "new", State: PromotionStateDeploying, Started: tc.started, URL: "previous"}
			got := p.observed(tc.observation, at)
			want := p
			want.State, want.Why = tc.state, tc.why
			want.Uncertain = tc.state == PromotionStateFailed && tc.observation.answer.State != adapter.Failed
			if tc.observation.deployErr == nil {
				want.Started, want.URL = true, tc.observation.answer.URL
			}
			if want.State != PromotionStateDeploying {
				want.Ended = &at
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestDeploymentJobsAppearBesideDispatchedChecks(t *testing.T) {
	at := time.Unix(1234, 0)
	p := Promotion{Commit: "tip", State: PromotionStateDeploying, Accepted: at}
	answer := adapter.DeployAnswer{State: adapter.Deploying, Jobs: []adapter.DeployJob{
		{Worker: "cloud", Name: "Install", State: "running", Step: "Verify", URL: "https://example/job", Started: at},
		{Worker: "cloud", Name: "Build", State: "passed", Started: at, Ended: at.Add(time.Minute)},
		{Worker: "cloud", Name: "Mac", State: "queued"},
		{Worker: "other", Name: "Test", State: "failed", Started: at, Ended: at.Add(time.Second)},
		{Worker: "other", Name: "Publish", State: "skipped"},
	}}
	now := p.observed(deploymentObservation{answer: answer}, at)
	status := func() *PoolStatus {
		s := &PoolStatus{OnDemand: []OnDemandWorker{{Name: "cloud", Installed: true, Jobs: []PoolJob{{Check: "test"}}, Done: []PoolDone{{Check: "previous", Since: at}}}}}
		s.addDeploymentJobs([]StageSnapshot{{Name: "publish", Environment: &EnvironmentSnapshot{Promotions: []Promotion{now}}}})
		return s
	}
	s := status()
	if len(s.OnDemand) != 2 || len(s.Workers) != 0 || len(s.Waiting) != 0 {
		t.Fatal(s)
	}
	w := s.OnDemand[0]
	if !w.Installed || w.Observed || len(w.Jobs) != 2 || w.Jobs[1].Step != "Verify" || w.Jobs[1].Kind != "publish" || w.Jobs[1].URL != "https://example/job" || len(w.Queued) != 1 || len(w.Done) != 2 || w.Done[0].Check != "Build" || w.Done[0].Seconds != 60 {
		t.Fatalf("%+v", w)
	}
	if other := s.OnDemand[1]; !other.Observed || len(other.Done) != 1 || other.Done[0].State != CheckStateFailed {
		t.Fatal(other)
	}
	now.unknown("timed out", at)
	if after := status().OnDemand[0]; len(after.Jobs) != 1 || len(after.Queued) != 0 {
		t.Fatal(after)
	}
}
