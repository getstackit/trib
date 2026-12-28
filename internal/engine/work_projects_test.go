package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// twoProjects has a pool for each of two projects behind one address, as trib host does.
func twoProjects(t *testing.T) (a, one, two *fixture, first, second *Pool, address string, names *atomic.Value) {
	t.Helper()
	a, one = twoMachines(t)
	_, two = shareFixture(t, newSerialFixture(t))
	names = new(atomic.Value)
	names.Store([]string{"one", "two"})
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+ProjectsPath, func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(names.Load()) })
	first, second = newPool(one.repo, testPassword, one.Trib.out), newPool(two.repo, testPassword, two.Trib.out)
	mux.Handle("/p/one/", http.StripPrefix("/p/one", first))
	mux.Handle("/p/two/", http.StripPrefix("/p/two", second))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return a, one, two, first, second, server.URL, names
}

func TestAWorkerSharesItsRoomBetweenProjects(t *testing.T) {
	a, one, two, first, second, address, _ := twoProjects(t)
	dir := t.TempDir()
	hold := func(f *fixture, name string) Job {
		return f.unpushed("echo > "+dir+"/"+name+"-$TRIB_SLOT; until test -e "+dir+"/go; do sleep 0.02; done", "fast")
	}
	started := func() int { found, _ := filepath.Glob(dir + "/*-*"); return len(found) }
	results := make(chan outcome, 8)
	run := func(p *Pool, job Job) {
		go func() {
			var out bytes.Buffer
			res, err := p.Run(context.Background(), job, &out)
			results <- outcome{res: res, err: err, output: out.Bytes()}
		}()
	}
	for range 4 {
		run(first, hold(one, "one"))
		run(second, hold(two, "two"))
	}
	eventually(t, "they wait", func() bool { return len(first.status().Waiting)+len(second.status().Waiting) == 2 })
	worker(t, a, address, "fast=3", 3)
	eventually(t, "it is full", func() bool { return started() == 3 })
	eventually(t, "each project knows what the other one has there", func() bool {
		for _, p := range []*Pool{first, second} {
			s := p.status()
			if len(s.Workers) != 1 || s.Workers[0].Running["fast"]+s.Workers[0].Elsewhere["fast"] != 3 {
				return false
			}
		}
		return true
	})
	time.Sleep(100 * time.Millisecond)
	if n := started(); n != 3 {
		t.Errorf("runs %d at once, want 3", n)
	}
	os.WriteFile(dir+"/go", nil, 0o644)
	for range 8 {
		if o := <-results; o.err != nil || !o.res.Passed() {
			t.Errorf("%+v, %v\n%s", o.res, o.err, o.output)
		}
	}
}

func TestAWorkerFollowsWhichProjectsThereAre(t *testing.T) {
	a, one, two, first, second, address, names := twoProjects(t)
	names.Store([]string{"one"})
	repo := Repo{Dir: t.TempDir()}
	if _, err := repo.run("init", "-q", "."); err != nil {
		t.Fatal(err)
	}
	take := map[string]int{Other: 2}
	local := newLocal(repo, 2)
	local.numbers = &slotNumbers{}
	c := &crew{workshop: &workshop{Trib: newTrib(repo, local, a.Trib.out), client: workClient, callFor: workCall, beat: workBeat, password: testPassword, base: address,
		offer: Offer{Name: "w", Take: take, Most: 2}}, bench: newBench(take, 2), every: 10 * time.Millisecond, at: map[string]context.CancelFunc{}}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); c.run(ctx, ctx) }()
	defer func() { stop(); <-done }()
	pass := func(p *Pool, f *fixture) {
		t.Helper()
		if res, err := p.Run(context.Background(), f.unpushed("true", "fast"), &bytes.Buffer{}); err != nil || !res.Passed() {
			t.Fatalf("%+v, %v", res, err)
		}
	}
	pass(first, one)
	if n := len(second.status().Workers); n != 0 {
		t.Fatalf("%d workers for a project that isn't there", n)
	}
	names.Store([]string{"two"})
	pass(second, two)
	eventually(t, "it leaves the first one", func() bool {
		first.mu.Lock()
		defer first.mu.Unlock()
		for _, w := range first.workers {
			if w.asks != nil {
				return false
			}
		}
		return true
	})
}

// Two projects can hand out a job before either knows of the other's.
func TestAJobThatFindsNoRoomGoesBack(t *testing.T) {
	a, b := twoMachines(t)
	p, address := pooled(t, b)
	bench := newBench(map[string]int{"fast": 1}, 1)
	other := &workshop{}
	if !bench.begin(t.Context(), other, "fast", time.Second) {
		t.Fatal("there was no room to begin with")
	}
	repo := a.repo
	w := &workshop{Trib: newTrib(repo, newLocal(repo, 1), a.Trib.out), client: workClient, callFor: workCall, beat: 10 * time.Millisecond, password: testPassword,
		base: address, offer: Offer{Name: "w", Take: map[string]int{"fast": 1}, Most: 1}, bench: bench}
	ended := make(chan outcome, 1)
	go func() {
		res, err := p.Run(context.Background(), b.unpushed("true", "fast"), &bytes.Buffer{})
		ended <- outcome{res: res, err: err}
	}()
	sent, err := w.next(t.Context(), nil) // which says nothing of the other project
	if err != nil || sent == nil {
		t.Fatal(sent, err)
	}
	w.do(t.Context(), t.Context(), sent)
	if said := b.said(); !strings.Contains(said, "  back  ") {
		t.Errorf("doesn't say that it came back:\n%s", said)
	}
	bench.end(other, "fast")
	if sent, err = w.next(t.Context(), nil); err != nil || sent == nil {
		t.Fatal(sent, err)
	}
	w.do(t.Context(), t.Context(), sent)
	if o := <-ended; o.err != nil || !o.res.Passed() {
		t.Errorf("%+v, %v", o.res, o.err)
	}
}
