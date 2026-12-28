package engine

import (
	"bytes"
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/getstackit/trib/adapter"
)

func TestLoadOfSeveralProjects(t *testing.T) {
	first, second := newPool(Repo{}, testPassword, new(bytes.Buffer)), newPool(Repo{}, testPassword, new(bytes.Buffer))
	a, b := httptest.NewServer(first), httptest.NewServer(second)
	defer a.Close()
	defer b.Close()
	three := 3
	at := map[string]string{a.URL: testPassword, b.URL: testPassword}
	if got := sharedLoad(t.Context(), planned{&three, 4}, at); got != first.load().and(second.load()) || got.pending {
		t.Errorf("two that answer: %+v", got)
	}
	if first.most != 4 || second.wanted == nil || *second.wanted != 3 {
		t.Error("they didn't hear how many workers there are going to be")
	}
	at[b.URL] = "a wrong password"
	if got := sharedLoad(t.Context(), planned{Most: 4}, at); !got.pending {
		t.Error("one that doesn't answer counts as having no work")
	}
}

func TestLoadsAddUp(t *testing.T) {
	for _, tt := range []struct{ a, b, want load }{
		// Both see the same workers, but not each other's line.
		{load{workers: 2, each: 3, busy: 1, waiting: 2}, load{workers: 2, each: 3, busy: 1, waiting: 1}, load{workers: 2, each: 3, busy: 1, waiting: 3}},
		// A new worker reached only one of them.
		{load{workers: 1, each: 3}, load{workers: 2, each: 3, aside: true}, load{workers: 2, each: 3, aside: true}},
		{load{draining: true}, load{pending: true, long: true}, load{draining: true, long: true, pending: true}},
	} {
		if got := tt.a.and(tt.b); got != tt.want {
			t.Errorf("%+v and %+v are %+v, want %+v", tt.a, tt.b, got, tt.want)
		}
	}
}

// Work of only one project brings workers, and they stay until neither has any.
func TestWorkersForSeveralProjects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var mu sync.Mutex // guards what follows
		var asked []int
		loads := [2]load{{workers: 1, each: 1}, {workers: 1, each: 1, busy: 1, waiting: 2}}
		done := make(chan struct{})
		go func() {
			defer close(done)
			keepWorkers(ctx, Scale{1, 4}, new(bytes.Buffer), func() load {
				mu.Lock()
				defer mu.Unlock()
				return loads[0].and(loads[1])
			}, func(int) {},
				func(want int) (adapter.WorkersAnswer, error) {
					mu.Lock()
					defer mu.Unlock()
					asked = append(asked, want)
					loads[0].workers, loads[1].workers = want, want
					return adapter.WorkersAnswer{}, nil
				})
		}()
		last := func() int {
			mu.Lock()
			defer mu.Unlock()
			if len(asked) == 0 {
				return 0
			}
			return asked[len(asked)-1]
		}
		time.Sleep(5 * time.Minute)
		if got := last(); got != 4 {
			t.Errorf("asked for %d at last, want 4", got)
		}
		mu.Lock()
		loads[1] = load{workers: 3, each: 1}
		mu.Unlock()
		time.Sleep(scaleIdle + 5*time.Minute)
		if got := last(); got != 1 {
			t.Errorf("asked for %d at last, want 1", got)
		}
		cancel()
		<-done
	})
}
