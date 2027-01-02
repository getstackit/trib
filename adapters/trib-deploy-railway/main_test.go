package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
	api "github.com/getstackit/trib/adapters/internal/railway"
)

// fake has the parts of Railway's API that matter. Its services are page, worker and watcher.
type fake struct {
	railway
	deployments map[string][]string // by service, newest first
	beforeRead  func(service string)
	started     []string
	saved       map[string]string // the commit Railway has for a service, if any
	staged      string            // what somebody else has staged
	meanwhile   string            // what they stage after trib looked
	merged      string            // override the patch returned by the staging mutation
	after       string            // a later edit, visible only on the next read
	next        map[string]string // what trib staged
	refuses     bool              // to apply it
	applied     int
}

func newFake(t *testing.T) *fake {
	f := &fake{deployments: map[string][]string{}, saved: map[string]string{}, next: map[string]string{}, staged: `{}`}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Project-Access-Token") != "token" {
			fmt.Fprint(w, `{"errors": [{"message": "Not Authorized"}]}`)
			return
		}
		var q struct {
			Query     string
			Variables struct {
				Input           struct{ ServiceID string }
				Service, Commit string
			}
		}
		var stage struct {
			Variables struct {
				Input struct {
					Services map[string]struct{ Source struct{ CommitSha string } }
				}
			}
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &q); err != nil {
			t.Error(err)
		}
		switch {
		case strings.Contains(q.Query, "projectToken"):
			fmt.Fprint(w, `{"data": {"projectToken": {"projectId": "p", "environmentId": "e", "environment": {"name": "production", "serviceInstances": {"edges": [
				{"node": {"serviceId": "s-page", "serviceName": "page"}}, {"node": {"serviceId": "s-worker", "serviceName": "worker"}}, {"node": {"serviceId": "s-watcher", "serviceName": "watcher"}}]}}}}}`)
		case strings.Contains(q.Query, "deployments"):
			if f.beforeRead != nil {
				f.beforeRead(q.Variables.Input.ServiceID)
			}
			var nodes []string
			for _, d := range f.deployments[q.Variables.Input.ServiceID] {
				nodes = append(nodes, `{"node": `+d+`}`)
			}
			fmt.Fprintf(w, `{"data": {"deployments": {"edges": [%s]}}}`, strings.Join(nodes, ","))
		case strings.Contains(q.Query, "environmentStagedChanges"):
			var services []string
			for id, commit := range f.saved {
				services = append(services, fmt.Sprintf(`%q: {"source": {"repo": "o/r", "commitSha": %q}}`, id, commit))
			}
			fmt.Fprintf(w, `{"data": {"environment": {"config": {"services": {%s}}}, "environmentStagedChanges": {"status": "STAGED", "patch": %s}}}`,
				strings.Join(services, ","), f.staged)
		case strings.Contains(q.Query, "environmentStageChanges"):
			if err := json.Unmarshal(body, &stage); err != nil {
				t.Error(err)
			}
			var services []string
			for id, s := range stage.Variables.Input.Services {
				f.next[id] = s.Source.CommitSha
				services = append(services, fmt.Sprintf(`%q: {"source": {"commitSha": %q}}`, id, s.Source.CommitSha))
			}
			f.staged = fmt.Sprintf(`{"services": {%s}%s}`, strings.Join(services, ","), f.meanwhile)
			if f.merged != "" {
				f.staged = f.merged
			}
			fmt.Fprintf(w, `{"data": {"environmentStageChanges": {"patch": %s}}}`, f.staged)
			if f.after != "" {
				f.staged = f.after
			}
		case strings.Contains(q.Query, "environmentPatchCommitStaged"):
			if !strings.Contains(q.Query, "skipDeploys: true") {
				t.Error("this would deploy")
			}
			if f.refuses {
				fmt.Fprint(w, `{"errors": [{"message": "Not Authorized"}]}`)
				return
			}
			f.applied++
			maps.Copy(f.saved, f.next)
			fmt.Fprint(w, `{"data": {"environmentPatchCommitStaged": "workflow"}}`)
		default:
			f.started = append(f.started, q.Variables.Service)
			f.add(q.Variables.Service, q.Variables.Commit, "BUILDING", time.Now())
			fmt.Fprint(w, `{"data": {"serviceInstanceDeployV2": "new"}}`)
		}
	}))
	t.Cleanup(srv.Close)
	f.railway = railway{api.Client{API: srv.URL, Token: "token"}}
	return f
}

func (f *fake) add(service, commit, status string, at time.Time) {
	d := fmt.Sprintf(`{"id": "d", "status": %q, "createdAt": %q, "meta": {"commitHash": %q, "repo": "o/r"}}`, status, at.Format(time.RFC3339Nano), commit)
	f.deployments[service] = append([]string{d}, f.deployments[service]...)
}

func TestServicesAreDeployedInOrder(t *testing.T) {
	f := newFake(t)
	asked := time.Now().Add(-time.Minute)
	for _, s := range []string{"s-page", "s-watcher"} {
		f.add(s, "new", "FAILED", asked.Add(-time.Hour)) // somebody tried before
		f.add(s, "old", "SUCCESS", asked.Add(-time.Minute))
	}
	want := func(state, why string, started int) {
		t.Helper()
		a, err := f.deploy(context.Background(), adapter.DeployRequest{Stage: "production", Commit: "new", Since: asked}, []string{"page", "watcher"})
		if err != nil || a.State != state || a.Why != why || len(f.started) != started {
			t.Fatalf("%+v, %v, started %v; want %s, %q", a, err, f.started, state, why)
		}
	}
	want("deploying", "page is queued", 1)
	want("deploying", "page is building", 1)
	f.add("s-page", "new", "SUCCESS", time.Now())
	want("deploying", "watcher is queued", 2)
	want("deploying", "watcher is building", 2)
	f.add("s-watcher", "new", "CRASHED", time.Now())
	want("failed", "watcher is crashed, but new is already running on page", 2)
	f.add("s-watcher", "new", "SUCCESS", time.Now())
	want("deployed", "", 2)
}

func TestWhatRunsAlreadyIsLeftAlone(t *testing.T) {
	f := newFake(t)
	f.add("s-page", "new", "SUCCESS", time.Now().Add(-time.Hour))
	a, err := f.deploy(context.Background(), adapter.DeployRequest{Stage: "production", Commit: "new", Since: time.Now()}, []string{"page"})
	if err != nil || a.State != "deployed" || len(f.started) > 0 {
		t.Errorf("%+v, %v, started %v", a, err, f.started)
	}
	// Not if something else came after it.
	f.add("s-page", "other", "SUCCESS", time.Now().Add(-time.Minute))
	a, err = f.deploy(context.Background(), adapter.DeployRequest{Stage: "production", Commit: "new", Since: time.Now()}, []string{"page"})
	if err != nil || a.State != "deploying" || len(f.started) != 1 {
		t.Errorf("%+v, %v, started %v", a, err, f.started)
	}
}

func TestNothingIsDeployedToTheWrongPlace(t *testing.T) {
	f := newFake(t)
	for _, c := range []struct{ stage, services, want string }{
		{"staging", "page", `the token is for the environment "production"`},
		{"production", "page,wacher", `no service called "wacher"`},
	} {
		_, err := f.deploy(context.Background(), adapter.DeployRequest{Stage: c.stage, Commit: "new"}, strings.Split(c.services, ","))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("err = %v, want %s", err, c.want)
		}
	}
	f.Token = "wrong"
	if _, err := f.deploy(context.Background(), adapter.DeployRequest{Stage: "production"}, []string{"page"}); err == nil || !strings.Contains(err.Error(), "Not Authorized") {
		t.Errorf("err = %v", err)
	}
	if len(f.started) > 0 {
		t.Errorf("started %v", f.started)
	}
}

func TestRailwaySavesWhatRuns(t *testing.T) {
	for name, c := range map[string]struct {
		saved, staged, meanwhile string
		refuses                  bool
		want, why                string
		applied                  int
	}{
		"older":            {saved: "old", want: "new", applied: 1},
		"the same":         {saved: "new", want: "new"},
		"follows main":     {saved: ""},
		"left by trib":     {saved: "old", staged: `{"services": {"s-page": {"source": {"commitSha": "other"}}}}`, want: "new", applied: 1},
		"somebody's":       {saved: "old", staged: `{"services": {"s-page": {"deploy": {"startCommand": "x"}}}}`, want: "old", why: "other changes are staged"},
		"a removal":        {saved: "old", staged: `{"services": {"s-other": null}}`, want: "old", why: "other changes are staged"},
		"a variable":       {saved: "old", staged: `{"sharedVariables": {"A": null}}`, want: "old", why: "other changes are staged"},
		"at the same time": {saved: "old", meanwhile: `, "sharedVariables": {"A": {"value": "b"}}`, want: "old", why: "at the same time"},
		"not allowed":      {saved: "old", refuses: true, want: "old", why: "Not Authorized"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			if c.staged != "" {
				f.staged = c.staged
			}
			f.saved["s-page"], f.meanwhile, f.refuses = c.saved, c.meanwhile, c.refuses
			f.add("s-page", "new", "SUCCESS", time.Now())
			a, err := f.deploy(context.Background(), adapter.DeployRequest{Stage: "production", Commit: "new", Since: time.Now().Add(-time.Minute)}, []string{"page"})
			if err != nil || a.State != "deployed" || !strings.Contains(a.Why, c.why) || (c.why == "") != (a.Why == "") {
				t.Errorf("%+v, %v; want %q", a, err, c.why)
			}
			if f.saved["s-page"] != c.want || f.applied != c.applied || len(f.started) > 0 {
				t.Errorf("saved %q, applied %d times, started %v; want %q, %d", f.saved["s-page"], f.applied, f.started, c.want, c.applied)
			}
		})
	}
}

func TestWhatRuns(t *testing.T) {
	f := newFake(t)
	f.add("s-page", "old", "REMOVED", time.Now())
	f.add("s-page", "new", "SUCCESS", time.Now())
	f.add("s-page", "newer", "BUILDING", time.Now())
	a, err := f.running(context.Background(), adapter.RunningRequest{Stage: "production"}, []string{"page", "watcher"})
	if err != nil || len(a.Services) != 1 || a.Services[0] != (adapter.Service{Name: "page", Commit: "new"}) {
		t.Errorf("%+v, %v", a, err)
	}
	f.add("s-page", "older", "NEEDS_APPROVAL", time.Now())
	f.add("s-page", "newest", "NEEDS_APPROVAL", time.Now())
	a, err = f.running(context.Background(), adapter.RunningRequest{Stage: "production"}, []string{"page"})
	if err != nil || len(a.Services) != 1 || a.Services[0].Commit != "new" || a.Services[0].Held == nil || a.Services[0].Held.Commit != "newest" || !strings.Contains(a.Services[0].Held.URL, "railway.com") {
		t.Errorf("%+v, %v", a, err)
	}
	if _, err := f.running(context.Background(), adapter.RunningRequest{Stage: "staging"}, []string{"page"}); err == nil {
		t.Error("it answers for another environment")
	}
}

func TestResumeWatcherDeployment(t *testing.T) {
	f := newFake(t)
	now := time.Now()
	req := adapter.DeployRequest{Stage: "production", Commit: "new", Since: now}
	f.add("s-page", "new", "SUCCESS", now.Add(-time.Hour))
	for _, status := range []string{"QUEUED", "BUILDING", "DEPLOYING", "FAILED"} {
		delete(f.deployments, "s-watcher")
		f.add("s-watcher", "new", status, now.Add(-time.Minute))
		a, err := f.deploy(t.Context(), req, []string{"page", "watcher"})
		if err != nil || a.State != adapter.Deploying || (status != "FAILED" && len(f.started) > 0) {
			t.Fatalf("%s: %+v, %v, started %v", status, a, err, f.started)
		}
	}
	if len(f.started) != 1 || f.started[0] != "s-watcher" {
		t.Fatalf("retry: %v", f.started)
	}
}

func TestEachStageHasItsOwnToken(t *testing.T) {
	t.Setenv("TRIB_ADAPTER_RAILWAY_TOKEN", "live")
	t.Setenv("TRIB_ADAPTER_RAILWAY_SERVICES", "page,watcher")
	t.Setenv("TRIB_ADAPTER_RAILWAY_TOKEN_PRE_PROD", "early")
	t.Setenv("TRIB_ADAPTER_RAILWAY_SERVICES_PRE_PROD", "early-page")
	t.Setenv("TRIB_ADAPTER_RAILWAY_TOKEN_QA", "qa")
	for stage, want := range map[string]string{"production": "live [page watcher]", "pre-prod": "early [early-page]"} {
		r, services, err := settings(stage)
		if got := fmt.Sprint(r.Token, " ", services); err != nil || got != want {
			t.Errorf("%s: got %s, %v", stage, got, err)
		}
	}
	if _, _, err := settings("qa"); err == nil {
		t.Error("it deploys the services of production with the token for qa")
	}
}

func TestRailwayProtectsStagedChanges(t *testing.T) {
	const wrong = `{"services":{"page":{"source":{"commitSha":"other"}}}}`
	const extra = `{"services":{"page":{"source":{"commitSha":"new","repo":"someone/else"}}}}`
	const removed = `{"services":{"page":{"source":null}}}`
	const one = `{"services":{"page":{"source":{"commitSha":"new"}}}}`
	for name, c := range map[string]struct {
		before, merged, after string
		two                   bool
	}{
		"unreadable staged patch": {before: "null"},
		"another service":         {before: `{"services":{"other":{"source":{"commitSha":"old"}}}}`},
		"existing repo change":    {before: extra},
		"existing source removal": {before: removed},
		"existing pin removal":    {before: `{"services":{"page":{"source":{"commitSha":null}}}}`},
		"existing empty pin":      {before: `{"services":{"page":{"source":{"commitSha":""}}}}`},
		"changed pin":             {merged: wrong},
		"new repo":                {merged: extra},
		"remove source":           {merged: removed},
		"missing service":         {merged: one, two: true},
		"missing patch":           {merged: "null"},
		"empty patch":             {merged: "{}"},
		"extra service":           {merged: `{"services":{"page":{"source":{"commitSha":"new"}},"other":{"source":{"commitSha":"new"}}}}`},
		"changed after staging":   {after: wrong},
		"removed after staging":   {after: "null"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			f.saved["page"], f.saved["worker"] = "old", "old"
			if c.before != "" {
				f.staged = c.before
			}
			f.merged, f.after = c.merged, c.after
			services := []string{"page"}
			if c.two {
				services = append(services, "worker")
			}
			err := f.pin(t.Context(), "e", services, "new", nil)
			if err == nil || f.applied != 0 || c.before != "" && len(f.next) != 0 {
				t.Errorf("staged %v, applied %d, error %v", f.next, f.applied, err)
			}
		})
	}
}

func TestRailwayResumesAnEarlierPin(t *testing.T) {
	f := newFake(t)
	f.saved["page"], f.saved["worker"] = "old", "old"
	f.staged = `{"services":{"page":{"source":{"commitSha":"earlier"}}}}`
	f.meanwhile = `, "sharedVariables": {}`
	if err := f.pin(t.Context(), "e", []string{"page", "worker"}, "new", nil); err != nil || f.applied != 1 || f.saved["page"] != "new" || f.saved["worker"] != "new" {
		t.Fatalf("saved %v, applied %d, error %v", f.saved, f.applied, err)
	}
}

// A Railway redeploy can restart the old watcher while the worker is rolling out.
func TestRetryAfterWatcherRedeploy(t *testing.T) {
	f := newFake(t)
	now := time.Now()
	req := adapter.DeployRequest{Stage: "production", Commit: "new", Since: now.Add(-time.Minute)}
	services := []string{"page", "worker", "watcher"}
	f.add("s-page", "new", "SUCCESS", now)
	f.add("s-worker", "new", "SUCCESS", now)
	f.add("s-watcher", "old", "REMOVED", now.Add(-time.Hour))
	redeploy := fmt.Sprintf(`{"id":"retry","status":"SUCCESS","createdAt":%q,"meta":{"commitHash":"old","reason":"redeploy"}}`, now.Format(time.RFC3339Nano))
	f.deployments["s-watcher"] = append([]string{redeploy}, f.deployments["s-watcher"]...)
	a, err := f.deploy(t.Context(), req, services)
	want := "watcher was redeployed on old, which conflicts with promotion of new, but new is already running on page and worker. Check Railway activity before retrying the promotion"
	if err != nil || a.State != adapter.Failed || a.Why != want || len(f.started) != 0 || len(f.next) != 0 {
		t.Fatalf("conflict: %+v, %v, started %v, staged %v", a, err, f.started, f.next)
	}

	// A new request after the conflict can resume at the watcher.
	req.Since = now.Add(time.Second)
	a, err = f.deploy(t.Context(), req, services)
	if err != nil || a.State != adapter.Deploying || len(f.started) != 1 || f.started[0] != "s-watcher" {
		t.Fatalf("retry: %+v, %v, started %v", a, err, f.started)
	}
}

func TestSupersededRollout(t *testing.T) {
	for _, status := range []string{"SUCCESS", "SLEEPING", "BUILDING", "DEPLOYING", "CRASHED"} {
		t.Run(status, func(t *testing.T) {
			f := newFake(t)
			now := time.Now()
			f.add("s-page", "wanted", "SUCCESS", now)
			f.add("s-page", "other", status, now.Add(time.Second))
			f.saved["s-page"] = "old"
			a, err := f.deploy(t.Context(), adapter.DeployRequest{Stage: "production", Commit: "wanted", Since: now.Add(-time.Minute)}, []string{"page", "watcher"})
			if err != nil || a.State != adapter.Failed || !strings.Contains(a.Why, "conflicts") || len(f.started) > 0 || len(f.next) > 0 {
				t.Fatalf("answer %+v, error %v, started %v, staged %v", a, err, f.started, f.next)
			}
		})
	}
}

func TestRolloutChangesBeforeNextServiceStarts(t *testing.T) {
	f := newFake(t)
	now := time.Now()
	f.add("s-page", "wanted", "SUCCESS", now)
	f.beforeRead = func(service string) {
		if service == "s-watcher" {
			f.add("s-page", "other", "BUILDING", now.Add(time.Second))
		}
	}
	_, err := f.deploy(t.Context(), adapter.DeployRequest{Stage: "production", Commit: "wanted", Since: now.Add(-time.Minute)}, []string{"page", "watcher"})
	if err == nil || !strings.Contains(err.Error(), "page no longer") || len(f.started) > 0 {
		t.Fatalf("error %v, started %v", err, f.started)
	}
}

func TestRolloutChangesBeforePin(t *testing.T) {
	for _, afterStaging := range []bool{false, true} {
		t.Run(fmt.Sprintf("after staging %v", afterStaging), func(t *testing.T) {
			f := newFake(t)
			now := time.Now()
			f.add("s-page", "wanted", "SUCCESS", now)
			f.add("s-watcher", "wanted", "SUCCESS", now)
			f.saved["s-page"] = "old"
			f.beforeRead = func(service string) {
				if (!afterStaging && service == "s-watcher") || (afterStaging && len(f.next) > 0) {
					f.add("s-page", "other", "SUCCESS", now.Add(time.Second))
				}
			}
			a, err := f.deploy(t.Context(), adapter.DeployRequest{Stage: "production", Commit: "wanted", Since: now.Add(-time.Minute)}, []string{"page", "watcher"})
			if err == nil || !strings.Contains(err.Error(), "page no longer") || a.State == adapter.Deployed || f.applied != 0 || (len(f.next) > 0) != afterStaging {
				t.Fatalf("answer %+v, error %v, staged %v, applied %d", a, err, f.next, f.applied)
			}
		})
	}
}

func TestRunningRequiresRevisionOfPreviouslyDeployedService(t *testing.T) {
	for _, status := range []string{"CRASHED", "COMPLETED", "REMOVED", "SUCCESS", "SLEEPING"} {
		t.Run(status, func(t *testing.T) {
			f := newFake(t)
			now := time.Now()
			f.add("s-page", "wanted", "SUCCESS", now)
			f.add("s-watcher", "old", "REMOVED", now)
			f.add("s-watcher", "", status, now.Add(time.Second))
			a, err := f.running(t.Context(), adapter.RunningRequest{Stage: "production"}, []string{"page", "watcher"})
			if err == nil || !strings.Contains(err.Error(), "watcher") || len(a.Services) != 0 {
				t.Fatalf("answer %+v, error %v", a, err)
			}
		})
	}
}

func TestRailwayRechecksStagedPatchAfterVerifyingDeployments(t *testing.T) {
	f := newFake(t)
	now := time.Now()
	f.add("s-page", "wanted", "SUCCESS", now)
	f.saved["s-page"] = "old"
	f.beforeRead = func(service string) {
		if len(f.next) > 0 {
			f.staged = `{"sharedVariables":{"A":{"value":"b"}}}`
		}
	}
	a, err := f.deploy(t.Context(), adapter.DeployRequest{Stage: "production", Commit: "wanted", Since: now.Add(-time.Minute)}, []string{"page"})
	if err != nil || a.State != adapter.Deployed || !strings.Contains(a.Why, "staged changes no longer match") || f.applied > 0 {
		t.Fatalf("answer %+v, error %v, applied %d", a, err, f.applied)
	}
}
