package engine

import (
	"io"
	"testing"
	"testing/synctest"
	"time"
)

func TestReportsFromAnExpiredAttemptAreIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPool(Repo{}, testPassword, io.Discard)
		claimed := 0
		task := &task{ctx: t.Context(), job: CheckJob{Check: "test", Doubt: func([]byte, time.Duration) { claimed++ }}.scheduled(), ended: make(chan outcome, 1)}
		p.put(task)
		claim := func(name string) attemptID {
			t.Helper()
			sent, ok := p.assignment(t.Context(), Offer{Name: name, Take: map[string]int{Other: 1}, Most: 1})
			if !ok {
				t.Fatal("no assignment")
			}
			id := attemptID(sent.ID)
			_, stop := p.beginReport(id)
			if stop == nil {
				t.Fatal("report rejected")
			}
			t.Cleanup(stop)
			return id
		}
		old := claim("first")
		p.report(old, JobNews{Leaves: true})
		current := claim("second")
		for _, line := range []JobNews{{Doubt: []byte("stale")}, {Closing: true}, {Error: "late"}, {Result: &Result{outcome: jobPassed}}} {
			if !p.report(old, line) {
				t.Fatal("late call still open")
			}
		}
		if claimed != 0 || task.errs != 0 || task.id != current || task.worker.closing || len(task.ended) != 0 {
			t.Fatal("an expired attempt affected its replacement")
		}
		p.report(current, JobNews{Result: &Result{outcome: jobPassed}})
		if got := <-task.ended; !got.res.Passed() {
			t.Fatal(got)
		}
	})
}

// A worker that is told to stop gives its job back while its call for another one is still open.
func TestAJobDoesNotGoBackToAWorkerThatStops(t *testing.T) {
	p := newPool(Repo{}, testPassword, io.Discard)
	offer := func(name string) (asks chan attemptID) {
		asks = make(chan attemptID, 1)
		p.register(Offer{Name: name, Most: 1, Take: map[string]int{Other: 1}}, asks)
		return asks
	}
	first := offer("stops")
	go p.Run(t.Context(), Job{Check: "a", Kind: Other}, io.Discard)
	id := <-first
	again := offer("stops")
	p.report(id, JobNews{Leaves: true})
	select {
	case <-again:
		t.Fatal("the worker that stops got it again")
	case <-offer("goes on"):
	}
}
