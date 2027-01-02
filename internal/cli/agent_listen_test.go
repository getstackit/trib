package cli

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

const exampleThread = "01234567-1234-1234-1234-123456789abc"

func localReturn(t *testing.T) (agentHome, subscription, engine.Request) {
	t.Helper()
	g := newGuarded(t, "")
	h := agentHome(filepath.Join(t.TempDir(), "private"))
	a := engine.AgentHandover{ID: engine.RequestID(strings.Repeat("a", 40)), Dir: g.dir, Branch: "feature", Commit: "abc", Target: "main", Agent: engine.Agent{Name: "codex", Session: exampleThread}}
	if err := h.register(a); err != nil {
		t.Fatal(err)
	}
	var w subscription
	if err := h.withBook(func(b *agentBook) error {
		w = b.Work[a.ID]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := engine.Request{Branch: a.Branch, SHA: a.Commit, State: engine.QueueStateReturned, Reason: engine.ReasonChangesRequested, Why: "untrusted feedback", Repair: &engine.Repair{Request: a.ID, Owner: "codex/" + exampleThread, Until: time.Now().Add(time.Hour)}}
	return h, w, r
}

func TestAgentListenerDisabled(t *testing.T) {
	h, w, _ := localReturn(t)
	t.Setenv("HOME", string(h))
	t.Setenv("XDG_CONFIG_HOME", string(h))
	t.Setenv("CODEX_THREAD_ID", exampleThread)
	t.Setenv(engine.SlotVariable, "")
	t.Setenv("TRIB_AGENT_LISTENER", "off")
	followHandover(w.AgentHandover)
	t.Setenv("TRIB_AGENT_LISTENER", "")
	t.Setenv(engine.SlotVariable, "0")
	followHandover(w.AgentHandover)
	home, err := userAgents()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(home.file("state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disabled listener touched the book: %v", err)
	}
}

func TestAgentRouting(t *testing.T) {
	_, w, r := localReturn(t)
	b := agentBook{Work: map[engine.RequestID]subscription{}}
	now := time.Now()
	if b.route(w, r, now) == "" {
		t.Fatal("resumed by default")
	}
	b.Codex = "/trusted/codex"
	for _, reason := range []engine.Reason{engine.ReasonChangesRequested, engine.ReasonCheckFailed, engine.ReasonConflict} {
		r.Reason = reason
		if why := b.route(w, r, now); why != "" {
			t.Fatal(why)
		}
	}
	for _, change := range []func(*subscription, *engine.Request){
		func(w *subscription, _ *engine.Request) { w.Agent.Name = "other" },
		func(w *subscription, _ *engine.Request) { w.Agent.Session = "--last" },
		func(_ *subscription, r *engine.Request) { r.Reason = engine.ReasonNeedsApproval },
		func(_ *subscription, r *engine.Request) { r.Repair.Request = "previous" },
		func(_ *subscription, r *engine.Request) { r.Repair.Owner = "someone else" },
		func(_ *subscription, r *engine.Request) { r.Repair.Available = true },
		func(_ *subscription, r *engine.Request) { r.Repair.Until = now },
	} {
		w, r := w, r
		claim := *r.Repair
		r.Repair = &claim
		change(&w, &r)
		if b.route(w, r, now) == "" {
			t.Fatal("resumed stale or unrelated request")
		}
	}
	for _, id := range []engine.RequestID{"first", "second"} {
		past := w
		past.Done, past.Attempted = now, true
		b.Work[id] = past
	}
	if b.route(w, r, now) == "" {
		t.Fatal("loop guard missed repeated failures")
	}
	r.Repair.Until = now.Add(48 * time.Hour)
	if why := b.route(w, r, now.Add(25*time.Hour)); why != "" {
		t.Fatal(why)
	}
}

func TestAgentHandoffsShareOneQueueAndSurviveRestart(t *testing.T) {
	h, w, r := localReturn(t)
	other := w.AgentHandover
	other.ID, other.Branch = "other", "next"
	if err := h.register(other); err != nil {
		t.Fatal(err)
	}
	var work []subscription
	if err := h.withBook(func(b *agentBook) error {
		b.Codex = "/trusted/codex"
		work = slices.Collect(maps.Values(b.Work))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reads, sent := 0, 0
	read := func(context.Context, string, string) (observations, error) {
		reads++
		if reads == 1 {
			return nil, errors.New("offline")
		}
		// The other marker has gone. An unrelated submission also came back.
		return observations{w.ID: r, "unrelated": r}, nil
	}
	send := func(_ context.Context, bin string, got subscription) string {
		sent++
		if got.ID != w.ID || bin != "/trusted/codex" {
			t.Fatal(got, bin)
		}
		if err := h.withBook(func(b *agentBook) error {
			if !b.Work[w.ID].Attempted || b.Work[w.ID].Done.IsZero() {
				t.Fatal("no reservation before queueing")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return "queued"
	}
	for range 3 {
		if err := h.observe(t.Context(), work, read, send); err != nil {
			t.Fatal(err)
		}
	}
	if reads != 3 || sent != 1 {
		t.Fatalf("reads %d, deliveries %d", reads, sent)
	}
	if err := h.withBook(func(b *agentBook) error {
		if b.active() || len(b.Work) != 1 || b.Work[w.ID].Note != "queued" {
			t.Fatal(b)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAgentConcurrentListeners(t *testing.T) {
	h, w, r := localReturn(t)
	lock, err := h.acquire()
	if err != nil || lock == nil {
		t.Fatal(err)
	}
	if err := h.listen(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err = h.withBook(func(b *agentBook) error { b.Codex = "/fake"; return nil }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	calls := make(chan bool, 8)
	for range 8 {
		wg.Go(func() {
			err := h.observe(t.Context(), []subscription{w}, func(context.Context, string, string) (observations, error) {
				return observations{w.ID: r}, nil
			}, func(context.Context, string, subscription) string { calls <- true; return "queued" })
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(calls) != 1 {
		t.Fatalf("got %d deliveries", len(calls))
	}
}

func TestCodexQueueUsesOnlyLocalIDs(t *testing.T) {
	_, w, _ := localReturn(t)
	bin := filepath.Join(t.TempDir(), "codex")
	t.Setenv("CODEX_THREAD_ID", "other")
	t.Setenv("TRIB_PASSWORD", "only in parent")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n[ -z \"$TRIB_PASSWORD$CODEX_THREAD_ID\" ] || exit 1\nprintf '%s\\n' \"$@\" > \"$0.args\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	w.Branch = "do not put this in a prompt"
	if got := queueCodex(t.Context(), bin, w); !strings.Contains(got, "resume requested") {
		t.Fatal(got)
	}
	data, err := os.ReadFile(bin + ".args")
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(args) != 6 || !slices.Equal(args[:4], []string{"queue", "--thread", exampleThread, "--message"}) || args[5] != "--resume" || !strings.Contains(args[4], string(w.ID)) || strings.Contains(args[4], w.Branch) {
		t.Fatal(args)
	}
}
