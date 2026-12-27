package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

func TestPublishForgeStatus(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("work", "origin/main", "one")
	head := a.git("rev-parse", "HEAD")
	a.handOver()
	b.pulls(adapter.Pull{Branch: "work", Head: head})
	b.mustTick()
	sent := map[string]adapter.StatusRequest{}
	report := func() error {
		a.queued()
		return a.repo.sendProgress(t.Context(), "main", "https://example.com", time.Time{}, sent)
	}
	a.answers("pulls", `{"sent":true}`)
	if err := report(); err != nil || sent[head].State != "pending" || !strings.Contains(sent[head].Description, "approval") {
		t.Fatal(err, sent)
	}
	a.answers("pulls", "invalid")
	if err := report(); err != nil {
		t.Fatal("repeated unchanged status", err)
	}
	b.pulls(adapter.Pull{Branch: "work", Head: head, Reviews: approved(head)})
	b.mustTick()
	if err := report(); err == nil || sent[head].State != "pending" {
		t.Fatal("lost failed update", err, sent)
	}
	a.answers("pulls", `{"sent":true}`)
	if err := report(); err != nil || sent[head].State != "success" {
		t.Fatal(err, sent)
	}
}
func TestProgressIncludesCheckDetails(t *testing.T) {
	q := &queueRead{Queue: &Queue{Worker: &Worker{Request: "x", Checks: []CheckStatus{{Name: "lint", Reused: true}, {Name: "test", State: CheckStateRunning}}}}, report: &QueueReport{}}
	req := Request{SHA: "x", State: QueueStateChecking}
	if state, desc := progressText(q, req, 0); state != "pending" || !strings.Contains(desc, "running test, reused lint") {
		t.Fatal(state, desc)
	}
	req.State = QueueStateReturned
	req.Why = "failed"
	if state, desc := progressText(q, req, 0); state != "failure" || !strings.Contains(desc, "trib explain") {
		t.Fatal(state, desc)
	}
}
