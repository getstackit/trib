package engine

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

func submitWithProof(t *testing.T, a *fixture) (string, plannedCheck, string) {
	t.Helper()
	a.work("topic", "file", "ok")
	head := a.git("rev-parse", "HEAD")
	config, err := a.repo.config(head)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := a.planChecks(config, config.Stages[0], head, nil)
	if err != nil {
		t.Fatal(err)
	}
	proof := trailer("good", checks[0].key, time.Second, thisPlatform)
	if _, err := a.publishRequest(t.Context(), "main", marker{head: head, name: "topic", branch: "topic", title: "plain"}, proof+"\n"); err != nil {
		t.Fatal(err)
	}
	return head, checks[0], proof
}

func TestRequestEvidenceSurvivesLanding(t *testing.T) {
	a, b := twoMachines(t)
	_, _, proof := submitWithProof(t, a)
	if q := b.queued().Requests[0]; len(q.FromRequest) != 1 || len(q.Unproven) != 0 {
		t.Fatalf("missing queued evidence: %+v", q)
	}
	b.mustTick()
	if a.runs() != 0 {
		t.Fatal("repeated local check")
	}
	if !strings.Contains(b.git("log", "-1", "--format=%B", b.remoteMain()), proof+" via=request") {
		t.Fatal("lost evidence at landing")
	}
	if times := a.see().Timings; len(times) != 1 || times[0].By != "commit" {
		t.Fatalf("local pass attributed to worker: %+v", times)
	}
	p, err := b.Prove(t.Context(), "main", b.remoteMain())
	if err != nil || !p.Checks[0].FromRequest {
		t.Fatal(p, err)
	}
}

// The request already carries a matching pass when a clean run disproves it.
// A replacement watcher must learn that from Git before trusting the request.
func TestDisprovedRequestEvidenceAfterRestart(t *testing.T) {
	a, b := twoMachines(t)
	b.useGitTransport()
	head, c, _ := submitWithProof(t, a)
	if q := b.queued().Requests[0]; len(q.FromRequest) != 1 {
		t.Fatalf("request did not initially supply evidence: %+v", q)
	}
	wrong := Disproof{Check: c.name, Key: c.key, Commit: head, Time: time.Now().UTC()}
	report := Report{Disproved: []Disproof{wrong}}
	if err := a.repo.publish(t.Context(), protocol.Live+c.kind, asJSON(t, report), true); err != nil {
		t.Fatal(err)
	}
	// Check the queue from the publisher, leaving b with the old refs.
	if q := a.queued().Requests[0]; len(q.FromRequest) != 0 || len(q.Unproven) != 1 {
		t.Fatalf("queue still trusts the disproved pass: %+v", q)
	}
	b.mustTick()
	if a.runs() != 1 {
		t.Fatalf("ran the check %d times, want one fresh run", a.runs())
	}
	merged := a.remoteMain()
	if got := b.git("rev-parse", merged+"^2"); got != head {
		t.Fatalf("merged %s, want %s", got, head)
	}
	if msg := b.git("log", "-1", "--format=%B", merged); strings.Contains(msg, "via=request") {
		t.Errorf("merge carried disproved evidence: %s", msg)
	}
}

func TestRequestEvidenceMatchesMerge(t *testing.T) {
	a, b := twoMachines(t)
	a.work("topic", "file", "ok")
	head := a.git("rev-parse", "HEAD")
	config, err := a.repo.config(head)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := a.planChecks(config, config.Stages[0], head, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.decide()
	c := checks[0]
	for _, e := range []evidence{
		{key: "stale", check: c.name, on: thisPlatform},
		{key: c.key, check: c.name, on: "other/cpu"},
		{key: c.key, check: c.name, on: thisPlatform, muted: []string{"expired"}},
		{key: c.key, check: c.name},
	} {
		b.requestProof(&c, []Request{{marker: RequestID(head), proofs: []evidence{e}}})
		if c.evidence != "" {
			t.Fatal("accepted", e)
		}
	}
}

func TestPlainCommitCarriesLocalPassAtSubmission(t *testing.T) {
	a, b := twoMachines(t)
	a.git("switch", "-qc", "topic")
	a.write("file", "checked")
	if err := a.Check(t.Context(), CommitOptions{}); err != nil {
		t.Fatal(err)
	}
	a.git("commit", "-qm", "plain")
	if missing, err := a.Unproven(t.Context(), "main"); err != nil || len(missing) != 0 {
		t.Fatal(missing, err)
	}
	a.write("broken", "staged later")
	a.handOver()
	q := b.queued().Requests[0]
	if len(q.FromRequest) != 1 {
		t.Fatalf("no pass for committed snapshot: %+v", q)
	}
	b.mustTick()
	if a.runs() != 1 || a.git("log", "-1", "--format=%B") != "plain" {
		t.Fatal(a.runs(), a.out, b.out)
	}
}

func TestChangedCommitDoesNotCarryLocalPass(t *testing.T) {
	a, b := twoMachines(t)
	a.git("switch", "-qc", "topic")
	a.write("file", "checked")
	if err := a.Check(t.Context(), CommitOptions{}); err != nil {
		t.Fatal(err)
	}
	a.write("file", "different")
	a.git("commit", "-qm", "plain")
	a.handOver()
	// Check the queue from the publisher, leaving b with the old refs.
	if q := a.queued().Requests[0]; len(q.FromRequest) != 0 || len(q.Unproven) != 1 {
		t.Fatal(q)
	}
	b.mustTick()
	if a.runs() != 2 {
		t.Fatal(a.runs(), a.out, b.out)
	}
}

func TestRequestEvidenceWithLongOrUnreadableReport(t *testing.T) {
	for _, mode := range []string{"older than 200", "malformed", "malformed on watcher"} {
		t.Run(mode, func(t *testing.T) {
			a, b := twoMachines(t)
			b.useGitTransport()
			head, c, _ := submitWithProof(t, a)
			report := "{"
			if mode == "older than 200" {
				blocked := []Disproof{{Key: c.key, Check: c.name, Commit: head}}
				for i := range 200 {
					blocked = disproving(blocked, []Disproof{{Check: c.name, Key: EvidenceKey(fmt.Sprintf("%032x", i))}})
				}
				report = asJSON(t, Report{Disproved: blocked})
			}
			ref := protocol.Live + c.kind
			if err := a.repo.publish(t.Context(), ref, report, true); err != nil {
				t.Fatal(err)
			}
			stop := func() {}
			if mode == "malformed on watcher" {
				stop = b.startReporting(t.Context())
			}
			err := tickWith(b.Trib)
			stop()
			if err != nil {
				t.Fatal(err)
			}
			if mode == "malformed on watcher" {
				if _, err := b.repo.report(c.kind); err == nil {
					t.Error("overwrote unreadable disproofs")
				}
			}
			tip := a.remoteMain()
			if b.git("rev-parse", tip+"^2") != head {
				t.Fatal("unexpected merge")
			}
			if a.runs() != 1 || strings.Contains(b.git("log", "-1", "--format=%B", tip), "via=request") {
				t.Error("landed using previously disproved request evidence")
			}
		})
	}
}
