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
			worker[0] = strings.Replace(worker[0], "DEPLOYING", "SUCCESS", 1)
			worker[1] = strings.Replace(worker[1], "SUCCESS", "REMOVED", 1)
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
			want := map[string]string{"recent": "start", "busy": "waiting", "overwrite": "failed"}[c.Fault]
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
	}
	data, err := json.Marshal(traces)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*resizeTrace, data, 0600); err != nil {
		t.Fatal(err)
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
