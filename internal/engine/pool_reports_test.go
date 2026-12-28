package engine

import (
	"encoding/json"
	"io"
	"reflect"
	"testing"
	"testing/synctest"
	"time"
)

func TestReportsFromAnExpiredAttemptAreIgnored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPool(Repo{}, testPassword, io.Discard)
		claimed := 0
		task := &task{ctx: t.Context(), job: CheckJob{Check: "test", Doubt: func([]byte, time.Duration) { claimed++ }}.scheduled(), ended: make(chan outcome, 1)}
		p.locked(func() { p.put(task) })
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
		p.report(old, workerLeaving{})
		current := claim("second")
		for _, line := range []workerEvent{jobRetry{output: []byte("stale")}, heartbeat{closing: true}, jobError{message: "late"}, jobFinished{result: Result{outcome: jobPassed}}} {
			if !p.report(old, line) {
				t.Fatal("late call still open")
			}
		}
		if claimed != 0 || task.errs != 0 || task.id != current || task.worker.closing || len(task.ended) != 0 {
			t.Fatal("an expired attempt affected its replacement")
		}
		p.report(current, jobFinished{result: Result{outcome: jobPassed}})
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
	p.report(id, workerLeaving{})
	select {
	case <-again:
		t.Fatal("the worker that stops got it again")
	case <-offer("goes on"):
	}
}

func TestWorkerEvents(t *testing.T) {
	for _, event := range []workerEvent{
		heartbeat{}, heartbeat{closing: true}, workerFull{}, workerLeaving{}, moreReports{},
		jobOutput("a line"), jobRetry{[]byte("failure"), time.Second},
		jobFinished{Result{outcome: jobPassed}, []byte("ok")},
		jobError{"no answer", &Untold{Checks: []string{"unit"}}},
	} {
		data, err := json.Marshal(event.line())
		if err != nil {
			t.Fatal(err)
		}
		var news jobNews
		if err := json.Unmarshal(data, &news); err != nil {
			t.Fatal(err)
		}
		if got := news.event(); !reflect.DeepEqual(got, event) {
			t.Fatalf("%T via %s: %+v", event, data, got)
		}
	}
	for _, line := range []jobNews{{Result: &Result{}, Error: "bad"}, {Full: true}, {More: true, Leaves: true}, {Untold: &Untold{}}, {Output: []byte("without result")}, {Doubt: []byte{}, Result: &Result{}}} {
		if got := line.event(); got != nil {
			t.Fatalf("accepted %+v as %T", line, got)
		}
	}
}

func TestWorkerSilentRetry(t *testing.T) {
	for _, took := range []time.Duration{0, time.Second} {
		data, err := json.Marshal(jobRetry{took: took}.line())
		if err != nil {
			t.Fatal(err)
		}
		var news jobNews
		if err := json.Unmarshal(data, &news); err != nil || news.Doubt == nil {
			t.Fatalf("older watcher missed retry: %s, %v", data, err)
		}
		if r, ok := news.event().(jobRetry); !ok || r.took != took || len(r.output) != 0 {
			t.Fatalf("retry: %+v", news)
		}
	}
	if r, ok := (jobNews{Took: time.Second}).event().(jobRetry); !ok || r.took != time.Second {
		t.Fatal("missed a silent retry from an older worker")
	}
}
