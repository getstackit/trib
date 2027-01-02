package engine

import (
	"testing"
	"time"
)

func TestAgentHandoverTracksExactRequest(t *testing.T) {
	a, b := twoMachines(t)
	agent := Agent{Name: "codex", Session: "local"}
	a.by = Makers{Agents: []Agent{agent}}
	var sent []AgentHandover
	a.OnHandover = func(h AgentHandover) { sent = append(sent, h) }
	a.work("topic", "broken", "")
	a.handOver()
	if len(sent) != 1 {
		t.Fatal(sent)
	}
	first := sent[0]
	if first.ID == "" || first.Dir != a.repo.Dir || first.Target != "main" || first.Branch != "topic" || first.Commit != a.git("rev-parse", "HEAD") || first.Agent != agent {
		t.Fatal(first)
	}
	read := func() map[RequestID]Request {
		t.Helper()
		got, err := a.AgentQueue(t.Context(), "main")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := read()[first.ID]; got.SHA != first.Commit || got.Repair != nil {
		t.Fatal(got)
	}
	_, turn := b.watcher()
	eventually(t, "broken branch returned", func() bool { turn(); return read()[first.ID].State == QueueStateReturned })
	req := read()[first.ID]
	if req.Repair == nil || req.Repair.Owner != "codex/local" || req.Repair.Request != first.ID || req.Reason != ReasonCheckFailed {
		t.Fatalf("return %+v, claim %+v", req, req.Repair)
	}
	if _, err := a.ChangeRepair(t.Context(), "main", RepairOptions{Branch: "topic", By: "codex/local", Release: true, Duration: time.Minute}); err != nil {
		t.Fatal(err)
	}
	if !read()[first.ID].Repair.Available {
		t.Fatal("missed release")
	}
	a.handOver()
	if len(sent) != 2 || sent[1].ID == first.ID || sent[1].Commit != first.Commit {
		t.Fatal(sent)
	}
	if q := read(); len(q) != 1 || q[sent[1].ID].SHA != first.Commit {
		t.Fatal(q)
	}
}
