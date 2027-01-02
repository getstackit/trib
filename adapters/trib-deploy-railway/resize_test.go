package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

var resizeCases = flag.String("sim.resize", "", "TLC resize counterexamples")
var resizeTrace = flag.String("sim.resizeTrace", "", "write Railway resize observations")

type resizeRow struct {
	Action, Decision string
}

func (f *fake) resize(commit, status string, at time.Time) {
	d := fmt.Sprintf(`{"id":"scale","status":%q,"createdAt":%q,"meta":{"commitHash":%q,"reason":"redeploy","vmScaleRedeploy":true}}`, status, at.Format(time.RFC3339Nano), commit)
	f.deployments["s-worker"] = append([]string{d}, f.deployments["s-worker"]...)
}

// Replay provider events in TLC order. Observe both the deployment answer
// and the mutation sent to Railway: "deploying" alone can also mean waiting.
func replayResize(t *testing.T, actions []string) []resizeRow {
	t.Helper()
	f := newFake(t)
	now := time.Now().Add(-time.Minute)
	req := adapter.DeployRequest{Stage: "production", Commit: "new", Since: now}
	f.add("s-worker", "old", "SUCCESS", now.Add(-time.Minute))
	var rows []resizeRow
	for i, action := range actions {
		at := now.Add(time.Duration(i+1) * time.Second)
		row := resizeRow{Action: action}
		switch action {
		case "PageReady":
			f.add("s-page", "new", "SUCCESS", at)
		case "StartResize":
			f.resize("old", "DEPLOYING", at)
		case "FinishResize":
			worker := f.deployments["s-worker"]
			for j, d := range worker {
				if strings.Contains(d, "DEPLOYING") {
					worker[j] = strings.Replace(d, "DEPLOYING", "SUCCESS", 1)
				} else if strings.Contains(d, "SUCCESS") {
					worker[j] = strings.Replace(d, "SUCCESS", "REMOVED", 1)
					break
				}
			}
		case "Skip":
			f.add("s-worker", "other", "SKIPPED", at)
		case "Undated":
			const undated = `{"id":"unknown-time","status":"SUCCESS","meta":{"commitHash":"old"}}`
			f.deployments["s-worker"] = append([]string{undated}, f.deployments["s-worker"]...)
		case "Replace":
			f.add("s-worker", "old", "SUCCESS", at)
		case "Poll":
			a, err := f.deploy(t.Context(), req, []string{"page", "worker", "watcher"})
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case a.State == adapter.Failed && len(f.started) == 0:
				row.Decision = "failed"
				t.Log(a.Why)
			case a.State == adapter.Deploying && len(f.started) == 0:
				row.Decision = "waiting"
			case a.State == adapter.Deploying && len(f.started) == 1 && f.started[0] == "s-worker":
				row.Decision = "start"
			default:
				t.Fatalf("unexpected answer %+v, started %v", a, f.started)
			}
		default:
			t.Fatalf("unknown resize action %q", action)
		}
		rows = append(rows, row)
	}
	return rows
}

func TestResizeCounterexamples(t *testing.T) {
	type schedule struct {
		Fault   string
		Actions []string
	}
	cases := []schedule{
		{"recent", strings.Fields("StartResize FinishResize PageReady Poll")},
		{"busy", strings.Fields("PageReady StartResize Poll")},
		{"recent", strings.Fields("StartResize FinishResize PageReady StartResize Poll FinishResize Poll")},
		{"undated", strings.Fields("PageReady Undated Poll")},
		{"skip", strings.Fields("PageReady StartResize Skip Poll")},
		{"skip", strings.Fields("Skip PageReady StartResize Poll")},
		{"overwrite", strings.Fields("Replace StartResize FinishResize PageReady Poll")},
	}
	if *resizeCases != "" {
		if err := json.Unmarshal([]byte(*resizeCases), &cases); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cases {
		t.Run(c.Fault, func(t *testing.T) {
			rows := replayResize(t, c.Actions)
			want := map[string]string{"recent": "start", "busy": "waiting", "start": "waiting", "overwrite": "failed", "skip": "waiting", "undated": "failed"}[c.Fault]
			if want == "" || len(rows) == 0 || rows[len(rows)-1].Decision != want {
				t.Fatalf("%v: want %s", rows, want)
			}
		})
	}
}

func TestResizeTrace(t *testing.T) {
	if *resizeTrace == "" {
		t.Skip("run script/formal --trace Resize")
	}
	traces := [][]resizeRow{
		replayResize(t, strings.Fields("StartResize PageReady Poll FinishResize Poll")),
		replayResize(t, strings.Fields("PageReady Replace StartResize FinishResize Poll")),
		replayResize(t, strings.Fields("PageReady Replace Skip StartResize FinishResize Poll")),
		replayResize(t, strings.Fields("PageReady Undated Poll")),
		replayResize(t, strings.Fields("PageReady StartResize Skip Poll FinishResize Poll")),
		replayResize(t, strings.Fields("Skip StartResize FinishResize PageReady Poll")),
	}
	data, err := json.Marshal(traces)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*resizeTrace, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestResizeAcrossUnsuccessfulAttempts(t *testing.T) {
	for _, status := range []string{"FAILED", "SKIPPED"} {
		for _, commit := range []string{"other", "new"} {
			t.Run(status+"/"+commit, func(t *testing.T) {
				f := newFake(t)
				now := time.Now()
				f.add("s-worker", "old", "REMOVED", now.Add(-time.Minute))
				f.add("s-worker", commit, status, now)
				f.resize("old", "SUCCESS", now.Add(time.Second))
				req := adapter.DeployRequest{Stage: "production", Commit: "new", Since: now}
				a, err := f.deploy(t.Context(), req, []string{"worker"})
				want, starts := adapter.Deploying, 1
				if commit == req.Commit {
					want, starts = adapter.Failed, 0
				}
				if err != nil || a.State != want || len(f.started) != starts {
					t.Fatalf("%+v, %v, started %v", a, err, f.started)
				}
			})
		}
	}
}

func TestResizeRequiresContinuousHistory(t *testing.T) {
	now := time.Now()
	for _, c := range []struct{ name, prior, status string }{
		{"truncated", "", ""},
		{"unknown commit", "", "REMOVED"},
		{"changed revision", "other", "REMOVED"},
		{"replaced target", "new", "REMOVING"},
		{"failed before promotion", "old", "FAILED"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			if c.status != "" {
				f.add("s-worker", c.prior, c.status, now.Add(-time.Minute))
			}
			f.resize("old", "SUCCESS", now)
			req := adapter.DeployRequest{Stage: "production", Commit: "new", Since: now}
			a, err := f.deploy(t.Context(), req, []string{"worker"})
			if err != nil || a.State != adapter.Failed || len(f.started) != 0 {
				t.Fatalf("%+v, %v, started %v", a, err, f.started)
			}
		})
	}
}
