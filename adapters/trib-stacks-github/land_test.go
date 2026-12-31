package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

// fake does what GitHub did on 2026-12-24: it refuses to change the base of a pull request in
// a stack, and only makes a stack of a chain.
type fake struct {
	base       map[int]string
	state      map[int]string
	stack      []int  // the only one
	refuse     string // a request that fails once
	head       map[int]string
	afterPatch func(int)
}

func sha(n int) string { return strings.Repeat(fmt.Sprint(n), 40) }

func (f *fake) pull(n int) map[string]any {
	repo := map[string]any{"full_name": "o/r"}
	head := f.head[n]
	if head == "" {
		head = sha(n)
	}
	p := map[string]any{"number": n, "state": f.state[n], "html_url": fmt.Sprint("u", n),
		"head": map[string]any{"ref": fmt.Sprint("b", n), "sha": head, "repo": repo}, "base": map[string]any{"ref": f.base[n], "repo": repo}}
	if f.state[n] == "merged" {
		p["state"], p["merged_at"] = "closed", "2026-12-24T14:00:00Z"
	}
	for _, s := range f.stack {
		if s == n {
			p["stack"] = map[string]any{"number": 9}
		}
	}
	return p
}

func (f *fake) serve(t *testing.T) github.Repo {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		what := r.Method + " " + r.URL.Path
		fail := func(why string) {
			w.WriteHeader(422)
			fmt.Fprintf(w, `{"message": "Validation Failed", "errors": [{"message": %q}]}`, why)
		}
		if r.ContentLength > 0 && r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(415)
			return
		}
		if what == f.refuse {
			f.refuse = ""
			fail("not now")
			return
		}
		var sent struct {
			Base  string
			Pulls []int `json:"pull_requests"`
		}
		json.NewDecoder(r.Body).Decode(&sent)
		var n int
		switch what {
		case "GET /pulls":
			all := []any{}
			for n := 3; n > 0; n-- {
				if (f.state[n] == "open") == (r.URL.Query().Get("state") == "open") {
					all = append(all, f.pull(n))
				}
			}
			json.NewEncoder(w).Encode(all)
		case "POST /stacks/9/unstack":
			f.stack = nil
			w.WriteHeader(204)
		case "POST /stacks":
			for i, n := range sent.Pulls {
				if i > 0 && f.base[n] != fmt.Sprint("b", sent.Pulls[i-1]) {
					fail("not a chain")
					return
				}
			}
			f.stack = sent.Pulls
			w.WriteHeader(201)
			fmt.Fprint(w, `{"number": 9}`)
		default:
			if _, err := fmt.Sscanf(r.URL.Path, "/pulls/%d", &n); err != nil {
				t.Errorf("unexpected %s", what)
			}
			if r.Method == http.MethodPatch {
				if f.pull(n)["stack"] != nil {
					fail("Cannot change the base branch because the pull request is part of a stack.")
					return
				}
				f.base[n] = sent.Base
				if f.afterPatch != nil {
					f.afterPatch(n)
				}
			}
			json.NewEncoder(w).Encode(f.pull(n))
		}
	}))
	t.Cleanup(srv.Close)
	return github.Repo{API: srv.URL}
}

func newFake(stack ...int) *fake {
	return &fake{base: map[int]string{1: "main", 2: "b1", 3: "b2"}, state: map[int]string{1: "open", 2: "open", 3: "open"}, stack: stack}
}

func testJournal(t *testing.T) *journal {
	t.Helper()
	j := &journal{path: filepath.Join(t.TempDir(), "changes")}
	j.initChanges()
	return j
}

func TestLanding(t *testing.T) {
	ctx := context.Background()
	chain, flat := map[int]string{1: "main", 2: "b1", 3: "b2"}, map[int]string{1: "main", 2: "main", 3: "main"}
	for _, stack := range [][]int{{1, 2, 3}, nil} { // and a chain made by hand
		f := newFake(stack...)
		repo := f.serve(t)
		p, err := plan(ctx, repo, "main", "b3")
		if err != nil || len(p.Members) != 3 || p.Combines || (p.Keep != "") != (stack != nil) ||
			p.Members[2] != (adapter.StackMember{Branch: "b3", Commit: sha(3), Into: "b2", Number: 3, URL: "u3"}) {
			t.Fatalf("%+v, %v", p, err)
		}
		if !reflect.DeepEqual(f.base, chain) {
			t.Fatal("looking changed something")
		}
		j := testJournal(t)
		f.refuse = "PATCH /pulls/3"
		if err := flatten(ctx, repo, "main", p, j); err == nil || !strings.Contains(err.Error(), "not now") {
			t.Fatal(err)
		}
		if err := flatten(ctx, repo, "main", p, j); err != nil || !reflect.DeepEqual(f.base, flat) {
			t.Fatalf("going on: %v, %v", err, f.base)
		}
		for range 2 {
			if a, err := finishWith(ctx, repo, adapter.FinishRequest{Target: "main", Plan: p}, j); err != nil || !a.Done || !reflect.DeepEqual(f.base, chain) || !reflect.DeepEqual(f.stack, stack) {
				t.Fatalf("putting it back: %v, %v, %v", err, f.base, f.stack)
			}
		}
		if err := flatten(ctx, repo, "main", p, j); err != nil {
			t.Fatal(err)
		}
		f.state = map[int]string{1: "merged", 2: "merged", 3: "merged"}
		if a, err := finishWith(ctx, repo, adapter.FinishRequest{Target: "main", Plan: p, Landed: true}, j); err != nil || !a.Done || a.Why != "" {
			t.Errorf("%+v, %v", a, err)
		}
	}
}

func TestPlan(t *testing.T) {
	ctx := context.Background()
	f := newFake(1, 2, 3)
	repo := f.serve(t)
	if _, err := plan(ctx, repo, "main", "b2"); err == nil || !strings.Contains(err.Error(), "left behind") {
		t.Errorf("from the middle: %v", err)
	}
	f.state[1] = "merged"
	if p, err := plan(ctx, repo, "main", "b3"); err != nil || len(p.Members) != 2 || p.Members[0].Number != 2 {
		t.Errorf("above what landed: %+v, %v", p, err)
	}
	f.state[1] = "closed"
	if _, err := plan(ctx, repo, "main", "b3"); err == nil || !strings.Contains(err.Error(), "b1 is below this") {
		t.Errorf("above what was given up: %v", err)
	}
	if _, err := plan(ctx, repo, "main", "other"); err == nil || !strings.Contains(err.Error(), "no open pull request") {
		t.Errorf("without one: %v", err)
	}
}

func TestPrepareRejectsNewBaseBeforeMakingAnyChanges(t *testing.T) {
	f := newFake(1, 2, 3)
	repo := f.serve(t)
	p, err := plan(t.Context(), repo, "main", "b3")
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"main", "other"} {
		f.base[3] = base
		if err := prepareWith(t.Context(), repo, "main", p, testJournal(t)); err == nil {
			t.Error("accepted a base changed after preview")
		}
		if f.base[2] != "b1" || f.base[3] != base || !reflect.DeepEqual(f.stack, []int{1, 2, 3}) {
			t.Fatalf("changed bases or dissolved the stack: %v, %v", f.base, f.stack)
		}
	}
}

func TestPrepareRestoresOnlyConfirmedChanges(t *testing.T) {
	f := newFake()
	repo := f.serve(t)
	p, err := plan(t.Context(), repo, "main", "b3")
	if err != nil {
		t.Fatal(err)
	}
	f.afterPatch = func(n int) {
		if n == 2 {
			f.base[3] = "other"
		}
	}
	if err := prepareWith(t.Context(), repo, "main", p, testJournal(t)); err == nil {
		t.Fatal("accepted a retarget during preparation")
	}
	if want := (map[int]string{1: "main", 2: "b1", 3: "other"}); !reflect.DeepEqual(f.base, want) {
		t.Fatalf("bases = %v, want %v", f.base, want)
	}
}

func TestAbortPreservesNewBaseAndHead(t *testing.T) {
	for _, changeHead := range []bool{false, true} {
		f := newFake(1, 2, 3)
		repo := f.serve(t)
		p, err := plan(t.Context(), repo, "main", "b3")
		if err != nil {
			t.Fatal(err)
		}
		j := testJournal(t)
		if err := prepareWith(t.Context(), repo, "main", p, j); err != nil {
			t.Fatal(err)
		}
		f.base[1] = "bottom-retargeted"
		want := "other"
		if changeHead {
			f.head = map[int]string{3: sha(4)}
			want = "main"
		}
		f.base[3] = want
		a, err := finishWith(t.Context(), repo, adapter.FinishRequest{Target: "main", Plan: p}, j)
		if err != nil || !a.Done || !strings.Contains(a.Why, "#3") {
			t.Fatalf("abort: %+v, %v", a, err)
		}
		if f.base[1] != "bottom-retargeted" || f.base[2] != "b1" || f.base[3] != want || f.stack != nil {
			t.Fatalf("overwrote new work: %v, %v", f.base, f.stack)
		}
	}
}

func TestFinishNamesClosedUnmergedPulls(t *testing.T) {
	f := newFake()
	repo := f.serve(t)
	p, err := plan(t.Context(), repo, "main", "b3")
	if err != nil {
		t.Fatal(err)
	}
	f.state = map[int]string{1: "merged", 2: "closed", 3: "closed"}
	a, err := finishWith(t.Context(), repo, adapter.FinishRequest{Target: "main", Plan: p, Landed: true}, testJournal(t))
	if err != nil || !a.Done || strings.Contains(a.Why, "#1") || !strings.Contains(a.Why, "#2 as closed without merging") || !strings.Contains(a.Why, "#3 as closed without merging") {
		t.Fatalf("finish: %+v, %v", a, err)
	}
}

func TestAbortAfterAnInterruptedPrepare(t *testing.T) {
	t.Chdir(t.TempDir())
	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v, %s", err, out)
	}
	f := newFake(1, 2, 3)
	repo := f.serve(t)
	p, err := plan(t.Context(), repo, "main", "b3")
	if err != nil {
		t.Fatal(err)
	}
	open := func() *journal {
		t.Helper()
		j, err := openJournal(t.Context(), repo, "main", p)
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	j := open()
	f.refuse = "PATCH /pulls/3"
	if err := flatten(t.Context(), repo, "main", p, j); err == nil {
		t.Fatal("the partial preparation should have failed")
	}
	j.close()
	if f.base[2] != "main" || f.stack != nil {
		t.Fatalf("expected a partially flattened stack: %v, %v", f.base, f.stack)
	}
	j = open()
	defer j.close()
	a, err := finishWith(t.Context(), repo, adapter.FinishRequest{Target: "main", Plan: p}, j)
	if err != nil || !a.Done || a.Why != "" {
		t.Fatalf("abort: %+v, %v", a, err)
	}
	if f.base[2] != "b1" || !reflect.DeepEqual(f.stack, []int{1, 2, 3}) {
		t.Fatalf("didn't restore the partial preparation: %v, %v", f.base, f.stack)
	}
}

func TestPrepareLeavesNativeStackAlreadyOnTarget(t *testing.T) {
	f := newFake(1)
	f.state[2], f.state[3] = "closed", "closed"
	repo := f.serve(t)
	p, err := plan(t.Context(), repo, "main", "b1")
	if err != nil {
		t.Fatal(err)
	}
	f.refuse = "POST /stacks/9/unstack"
	if err := prepareWith(t.Context(), repo, "main", p, testJournal(t)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.stack, []int{1}) || f.base[1] != "main" {
		t.Fatalf("unnecessarily dissolved the native stack: %v, %v", f.base, f.stack)
	}
}
