package engine

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestPollLoop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		wake := make(bell, 1)
		p := pollLoop{stagger: time.Second, every: time.Minute, wake: wake, problem: "promote"}
		var out strings.Builder
		offline := errors.New("offline")
		var rounds atomic.Int32
		wait := p.start(ctx, &out, func(woken bool) (bool, error) {
			round := rounds.Add(1)
			if woken != (round == 3) {
				t.Errorf("round %d woken = %t", round, woken)
			}
			switch round {
			case 1:
				return true, nil // catch up at once
			case 4:
				return false, nil // report the next failure again
			default:
				return true, offline // pause even though more work is pending
			}
		})
		check := func(want int32) {
			t.Helper()
			synctest.Wait()
			if got := rounds.Load(); got != want {
				t.Fatalf("got %d rounds, want %d", got, want)
			}
		}
		check(0)
		time.Sleep(p.stagger)
		check(2)
		time.Sleep(p.every / 2)
		wake.ring()
		check(3)
		time.Sleep(p.every / 2)
		check(3)
		time.Sleep(p.every / 2)
		check(4)
		time.Sleep(p.every)
		check(5)
		cancel()
		wait()
		check(5)
		if got := out.String(); got != "promote: offline\npromote: offline\n" {
			t.Errorf("reports = %q", got)
		}
	})
}
