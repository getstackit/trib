package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLinearTrace(t *testing.T) {
	for _, data := range []string{
		`[[[2,{"head":2}],{"name":"Inspect"},[3,{}]],[[1,{}],{"name":"Break"},[2,{"head":1}]]]`,
		`[[[1,{}],{"name":"Break"},[2,{}]],[[3,{}],{"name":"Inspect"},[4,{}]]]`,
	} {
		_, err := linearEdges([]byte(`{"counterexample":{"action":` + data + `}}`))
		if err == nil || !strings.Contains(err.Error(), "linear trace") {
			t.Fatal(err)
		}
	}
}

func TestUnsupportedInterruptions(t *testing.T) {
	steps := func(names string) []edge {
		var edges []edge
		for name := range strings.FieldsSeq(names) {
			edges = append(edges, edge{name: name})
		}
		return edges
	}
	workers := func(pcs ...string) object {
		var states []any
		for _, pc := range pcs {
			states = append(states, object{"pc": pc})
		}
		return object{"workers": states}
	}
	refuse := func(model, reason string, edges []edge) {
		t.Helper()
		_, err := project(model, "lease", "", edges)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: expected %q, got %v", model, reason, err)
		}
	}
	refuse("Depot", "missing Depot worker", steps("Lookup"))
	refuse("Depot", "unsupported Depot action", steps("Delete"))
	repair := steps("Break Inspect Plan Crash")
	repair[1].after = object{"local": object{"pc": "retry"}}
	refuse("Quarantine", "interruption", repair)
	refuse("Disproof", "cannot replay", steps("Stage Timeout Publish"))
	landing := steps("Prepare Submit Prepare Rewrite Scan Scan Scan Scan Submit Cleanup Cleanup")
	for i, id := range map[int]int{0: 1, 1: 1, 2: 2, 8: 2} {
		landing[i].context = object{"i": float64(id)}
	}
	for i, pc := range map[int]string{4: "idle", 5: "branch", 6: "readA", 7: "markers", 9: "confirm", 10: "delete"} {
		landing[i].before = workers(pc)
	}
	refuse("Landing", "cannot interrupt", landing)
	evidence := steps("Deliver Plan Restart Use")
	evidence[0].before = object{"worker": "linux", "anywhere": false, "source": "commit", "on": "linux"}
	refuse("Evidence", "unsupported Evidence action Restart", evidence)
	takeover := steps("Allow Read Publish")
	for i, actor := range []int{1, 0, 1} {
		old := []any{object{"kind": "repair"}, object{"kind": "claim"}}
		changed := []any{object{"kind": "repair"}, object{"kind": "claim"}}
		changed[actor].(object)["pc"] = "next"
		takeover[i].before = object{"local": old}
		takeover[i].after = object{"local": changed}
	}
	refuse("Takeover", "cannot interrupt lease", takeover)
	deployment := steps("ReadPass Review ObserveProd Accept")
	deployment[0].before = object{"fast": []any{float64(0), float64(2)}}
	deployment[2].after = object{"prod": float64(2)}
	refuse("Deployment", "cannot interrupt", deployment)
	hotfix := steps("Begin ReadPromotions Ask ReadTag Land")
	hotfix[0].before, hotfix[1].before = object{"tag": float64(0)}, object{"tag": float64(0)}
	refuse("Hotfix", "from the first version", hotfix)
	hotfix[2].after = object{"asked": object{"from": float64(0), "target": float64(1)}}
	refuse("Hotfix", "cannot interrupt", hotfix)
	hotfix[1].before = object{"tag": float64(1)}
	refuse("Hotfix", "changed during the checks", hotfix)
	refuse("Rollout", "two rollout workers", []edge{{name: "Next", before: workers("idle", "idle"), after: workers("ready")}})
	refuse("Rollout", "ambiguous worker", []edge{{name: "Next", before: workers("idle", "idle"), after: workers("ready", "ready")}})
	collected := workers("idle", "idle")
	collected["phase"] = "ready"
	refuse("Rollout", "cannot split rollOut", []edge{
		{name: "Next", before: workers("result", "idle"), after: collected},
		{name: "Refuse"},
	})
	refuse("Rollout", "inside rollOut", []edge{
		{name: "Next", before: workers("ready", "idle"), after: workers("start", "idle")},
		{name: "Refuse"},
		{name: "Next", before: workers("start", "idle"), after: workers("result", "idle")},
	})
}

func TestUnorderedEdges(t *testing.T) {
	data := `{"counterexample":{"action":[[[2,{"a":1,"b":2}],{"name":"Resume"},[3,{}]],[[1,{}],{"name":"Break"},[2,{"b":2,"a":1}]]]}}`
	edges, err := linearEdges([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	s, err := project("Quarantine", "again", "NoDuplicate", edges)
	if err != nil {
		t.Fatal(err)
	}
	result, err := json.Marshal(s)
	if err != nil || string(result) != `{"Fault":"again","Actions":["Break","Resume"]}` {
		t.Fatal(string(result), err)
	}
}
