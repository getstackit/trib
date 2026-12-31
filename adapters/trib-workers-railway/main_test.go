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
}

func newWorker(t *testing.T) *fakeWorker {
	f := &fakeWorker{configured: 1, live: 1, deployment: 1, status: "SUCCESS"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Query     string
			Variables struct{ Input deployConfig }
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		switch {
		case strings.Contains(q.Query, "projectToken"):
			fmt.Fprint(w, `{"data": {"projectToken": {"projectId": "p", "environmentId": "e", "environment": {"name": "production", "serviceInstances": {"edges": [
				{"node": {"serviceId": "s-worker", "serviceName": "worker"}}]}}}}}`)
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
			if !strings.Contains(q.Query, "meta") {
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
			fmt.Fprintf(w, `{"data": {"deployments": {"edges": [{"node": {"id": "d%d", "status": %q, "meta": %s}}]}}}`, f.deployment, f.status, meta)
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
	ask(0, 1, nil, 0) // Railway keeps at least one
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
