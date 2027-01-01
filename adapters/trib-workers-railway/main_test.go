package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

type fakeWorker struct {
	railway
	status            string
	configured, live  int
	deployment        int
	drain             int
	auto, multiregion bool
	legacy, noMeta    bool
	reads, failRead   int
	redeploys         int
	redeployReply     string
	updates           []int
	stopped           bool
	changes           []bool
	changeReply       string
}

func newWorker(t *testing.T) *fakeWorker {
	f := &fakeWorker{configured: 1, live: 1, deployment: 1, status: "SUCCESS"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Query     string
			Variables struct {
				Input deployConfig
				ID    string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		switch {
		case strings.Contains(q.Query, "projectToken"):
			fmt.Fprint(w, `{"data": {"projectToken": {"projectId": "p", "environmentId": "e", "environment": {"name": "production", "serviceInstances": {"edges": [
				{"node": {"serviceId": "s-worker", "serviceName": "worker"}}]}}}}}`)
		case strings.Contains(q.Query, "deploymentStop("), strings.Contains(q.Query, "deploymentRestart("):
			if q.Variables.ID != fmt.Sprintf("d%d", f.deployment) {
				t.Errorf("changed the wrong deployment: %s", q.Variables.ID)
			}
			stop := strings.Contains(q.Query, "deploymentStop(")
			f.changes = append(f.changes, stop)
			if f.changeReply == "refuses" {
				fmt.Fprint(w, `{"data":{"changed":false}}`)
				return
			}
			f.stopped = stop
			if f.changeReply == "lost" {
				http.Error(w, "response lost", http.StatusBadGateway)
				return
			}
			fmt.Fprint(w, `{"data":{"changed":true}}`)
		case strings.Contains(q.Query, "serviceInstanceUpdate("):
			if q.Variables.Input.MultiRegionConfig["us-east"] == nil {
				t.Error("the update does not set the region's replica count")
				return
			}
			f.configured = q.Variables.Input.MultiRegionConfig["us-east"].NumReplicas
			f.updates = append(f.updates, f.configured)
			if f.auto {
				f.deploy()
			}
			fmt.Fprint(w, `{"data": {"serviceInstanceUpdate": true}}`)
		case strings.Contains(q.Query, "serviceInstanceRedeploy("):
			f.redeploys++
			switch f.redeployReply {
			case "refuses":
				fmt.Fprint(w, `{"data": {"serviceInstanceRedeploy": false}}`)
			case "lost":
				f.deploy()
				http.Error(w, "response lost", http.StatusBadGateway)
			default:
				f.deploy()
				fmt.Fprint(w, `{"data": {"serviceInstanceRedeploy": true}}`)
			}
		case strings.Contains(q.Query, "deployments("):
			f.reads++
			if f.failRead == f.reads {
				http.Error(w, "temporarily unavailable", http.StatusBadGateway)
				return
			}
			if !strings.Contains(q.Query, "meta") || !strings.Contains(q.Query, "deploymentStopped") {
				t.Error("the query does not request the deployment snapshot")
			}
			deploy := fmt.Sprintf(`{"multiRegionConfig": {"us-east": {"numReplicas": %d}, "us-west": null}}`, f.live)
			if f.legacy {
				deploy = fmt.Sprintf(`{"region": "us-east", "numReplicas": %d}`, f.live)
			}
			meta := fmt.Sprintf(`{"serviceManifest": {"deploy": %s}}`, deploy)
			if f.noMeta {
				meta = "null"
			}
			fmt.Fprintf(w, `{"data": {"deployments": {"edges": [{"node": {"id": "d%d", "status": %q, "deploymentStopped": %t, "meta": %s}}]}}}`, f.deployment, f.status, f.stopped, meta)
		case strings.Contains(q.Query, "environment("):
			west := "null"
			if f.multiregion {
				west = `{"numReplicas": 1}`
			}
			fmt.Fprintf(w, `{"data": {"environment": {"config": {"services": {"s-worker": {"deploy": {
				"drainingSeconds": %d, "multiRegionConfig": {"us-east": {"numReplicas": %d}, "us-west": %s}}}}}}}}`, f.drain, f.configured, west)
		default:
			t.Errorf("unexpected query %s", q.Query)
		}
	}))
	t.Cleanup(srv.Close)
	f.API, f.Token = srv.URL, "token"
	return f
}

func (f *fakeWorker) deploy() {
	f.stopped = false
	f.live = f.configured
	f.deployment++
}

func TestWorkers(t *testing.T) {
	f := newWorker(t)
	ask := func(want, have int, updates []int, redeploys int) {
		t.Helper()
		f.updates, f.redeploys = nil, 0
		a, err := f.workers(t.Context(), want, "worker")
		if err != nil || a.Have != have || a.CanDrain != (f.drain == 600) || !slices.Equal(f.updates, updates) || f.redeploys != redeploys {
			t.Errorf("%+v, %v; want %d, updates %v and %d redeploys; got updates %v and %d redeploys",
				a, err, have, updates, redeploys, f.updates, f.redeploys)
		}
	}
	ask(1, 1, nil, 0)
	f.drain = 10
	ask(1, 1, nil, 0)
	f.drain, f.legacy = 600, true
	ask(1, 1, nil, 0) // a legacy snapshot still confirms this size
	f.legacy = false
	ask(2, 2, []int{2}, 1)
	f.auto = true
	ask(1, 1, []int{1}, 0)
	f.status = "BUILDING"
	ask(2, 1, nil, 0) // the rollout in progress comes first

	if _, err := f.workers(t.Context(), 2, "other"); err == nil {
		t.Error("there is no such service")
	}
	f.multiregion = true
	if _, err := f.workers(t.Context(), 3, "worker"); err == nil || len(f.updates) > 0 {
		t.Errorf("it chose a region: %v", err)
	}
}

func TestWorkersResumeResize(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		readFails bool
		auto      bool
		reply     string
		redeploys int
	}{
		{name: "failed read after configuration update", readFails: true, redeploys: 1},
		{name: "failed read after automatic redeploy", readFails: true, auto: true},
		{name: "redeploy refused", reply: "refuses", redeploys: 2},
		{name: "redeploy response lost", reply: "lost", redeploys: 1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			f := newWorker(t)
			f.auto, f.redeployReply = scenario.auto, scenario.reply
			if scenario.readFails {
				f.failRead = 2
			}
			if _, err := f.workers(t.Context(), 2, "worker"); err == nil {
				t.Fatal("the first resize should have failed")
			}
			f.redeployReply = ""
			// The next poll has only the provider's configuration and deployment.
			r := railway{Client: f.Client}
			a, err := r.workers(t.Context(), 2, "worker")
			if err != nil || a.Have != 2 || f.live != 2 || !slices.Equal(f.updates, []int{2}) || f.redeploys != scenario.redeploys {
				t.Fatalf("retry: answer %+v, err %v, live %d, updates %v, redeploys %d",
					a, err, f.live, f.updates, f.redeploys)
			}
		})
	}
}

func TestWorkersRequireReplicaCountFromDeployment(t *testing.T) {
	f := newWorker(t)
	f.noMeta, f.configured = true, 2
	if a, err := f.workers(t.Context(), 2, "worker"); err == nil || a.Have == 2 || f.redeploys > 0 {
		t.Fatalf("answer %+v, error %v, redeploys %d", a, err, f.redeploys)
	}
}

func TestStopAndRestartWorkers(t *testing.T) {
	f := newWorker(t)
	f.live, f.configured = 3, 3
	for _, want := range []int{0, 0, 3, 3, 0} {
		a, err := f.workers(t.Context(), want, "worker")
		if err != nil || a.Have != want || f.stopped != (want == 0) {
			t.Fatalf("want %d, stopped %t: %+v, %v", want, f.stopped, a, err)
		}
	}
	if !slices.Equal(f.changes, []bool{true, false, true}) || len(f.updates) != 0 || f.redeploys != 0 {
		t.Fatalf("stop requests %v, updates %v, redeploys %d", f.changes, f.updates, f.redeploys)
	}
	// A smaller queue can wake the pool directly at a different size.
	f.auto = true
	a, err := f.workers(t.Context(), 1, "worker")
	if err != nil || a.Have != 1 || f.stopped || len(f.changes) != 3 || !slices.Equal(f.updates, []int{1}) {
		t.Fatalf("wake to one: %+v, %v, changes %v, updates %v", a, err, f.changes, f.updates)
	}
}

func TestRetryWorkerStopAndRestart(t *testing.T) {
	for _, want := range []int{0, 1} {
		f := newWorker(t)
		f.stopped = want == 1
		for _, reply := range []string{"refuses", "lost", ""} {
			f.changeReply = reply
			r := railway{Client: f.Client}
			a, err := r.workers(t.Context(), want, "worker")
			if (err == nil) != (reply == "") || (err == nil && a.Have != want) {
				t.Fatalf("want %d, reply %q: %+v, %v", want, reply, a, err)
			}
		}
		if len(f.changes) != 2 || f.stopped != (want == 0) {
			t.Fatalf("want %d, changes %v, stopped %t", want, f.changes, f.stopped)
		}
	}
}

func TestLeaveWorkerRolloutAlone(t *testing.T) {
	f := newWorker(t)
	f.status = "DEPLOYING"
	for _, want := range []int{0, 1} {
		f.stopped = want == 1
		if a, err := f.workers(t.Context(), want, "worker"); err != nil || a.Why == "" || len(f.changes) != 0 {
			t.Fatalf("want %d, changes %v: %+v, %v", want, f.changes, a, err)
		}
	}
}
