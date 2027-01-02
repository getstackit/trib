package engine

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"miren.dev/proof/constrain"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/held"
)

// maxPending limits the backlog while the remote can't be reached.
// Keep at least the latest change to each report, even if those alone exceed it.
const maxPending = 2000

// recorded counts the events of this process.
var recorded atomic.Int64

// recorder writes events down without holding up whatever they are about. A nil recorder
// does nothing.
type recorder struct {
	log      *eventLog
	sending  sync.Mutex // so that they are written down in order
	mu       sync.Mutex
	pending  []Event
	previous map[requestCheck]EvidenceKey // diagnostics only
	tries    checkTries
	back     map[string]bool // landings whose work came back
	over     map[string]bool // landings that the observer ended
	wake     chan struct{}
}

func _() {
	var r recorder
	constrain.GuardedBy(&r.pending, &r.mu)
	constrain.GuardedBy(&r.previous, &r.mu)
	constrain.GuardedBy(&r.tries, &r.mu)
	constrain.GuardedBy(&r.back, &r.mu)
	constrain.GuardedBy(&r.over, &r.mu)
}

func newRecorder(repo Repo, branch string) *recorder {
	log := newEventLog(repo, branch)
	log.sender = rand.Text()
	return &recorder{log: log, wake: make(chan struct{}, 1), tries: checkTries{}}
}

// record notes that something happened. Events without a time happened now.
func (r *recorder) record(events ...Event) {
	if r == nil || len(events) == 0 {
		return
	}
	r.mu.Lock()
	var all []Event
	for _, e := range events {
		if e.Time.IsZero() {
			e.Time = time.Now() // before what it takes for granted gets one
		}
		all = append(all, r.tries.follow(e)...)
	}
	r.noteReturns(all)
	r.pending = limitPending(follow(r.pending, all))
	r.mu.Unlock()
	r.poke()
}

// Drop the oldest ordinary events first. Losing either the live report
// or its invalidations can change which passes the next watcher trusts.
// follow has already coalesced changes to the same report.
func limitPending(events []Event) []Event {
	extra := len(events) - maxPending
	if extra <= 0 {
		return events
	}
	return slices.DeleteFunc(events, func(e Event) bool {
		if extra == 0 || e.about != "" {
			return false
		}
		extra--
		return true
	})
}

// follow puts events after others that weren't written down yet. What those said about a
// report no longer matters if it changed again.
func follow(pending, events []Event) []Event {
	for _, e := range events {
		if e.Time.IsZero() {
			e.Time = time.Now()
		}
		e.Time = e.Time.UTC().Truncate(time.Millisecond)
		if e.once == 0 {
			e.once = recorded.Add(1)
		}
		if e.about != "" {
			if i := slices.IndexFunc(pending, func(p Event) bool { return p.about == e.about }); i >= 0 {
				if pending[i].prior != nil {
					e.prior = pending[i].prior
					pending[i].prior = nil
				}
				if pending[i].about, pending[i].now = "", nil; pending[i].Kind == Noted {
					pending = slices.Delete(pending, i, i+1)
				}
			}
		}
		pending = append(pending, e)
	}
	return pending
}

// changing says that some events are how a report got to be what it is now. There may be
// nothing else to say about it.
func changing(events []Event, about string, now []byte) []Event {
	if len(events) == 0 {
		events = []Event{{Kind: Noted}}
	}
	for i := range events {
		events[i].part = about
	}
	last := &events[len(events)-1]
	last.about, last.now = about, now
	return events
}

// flush writes down what is pending, and then some events that only happen if what is
// alongside gets there too.
func (r *recorder) flush(ctx context.Context, with git.Transaction, events ...Event) error {
	r.sending.Lock()
	defer r.sending.Unlock()
	r.mu.Lock()
	for i, e := range events {
		// The lander can still think that this waits, and would open its landing again.
		if e.Kind == WorkReleased && r.over[e.Landing] {
			events[i].Landing = ""
		}
	}
	r.noteReturns(events)
	pending := r.pending
	r.pending = nil
	r.mu.Unlock()
	err := r.log.add(ctx, follow(slices.Clone(pending), events), with)
	if err != nil {
		r.mu.Lock()
		r.pending = limitPending(follow(pending, r.pending))
		r.mu.Unlock()
	}
	return err
}

// noteReturns remembers what the lander handed back, for the observer, and the other way
// around what the observer saw end.
func (r *recorder) noteReturns(events []Event) {
	constrain.Holds(func() *sync.Mutex { return &r.mu })
	held.Must(&r.mu)
	for _, e := range events {
		switch {
		case e.Landing == "":
		case e.Kind == WorkReturned:
			if r.back == nil {
				r.back = map[string]bool{}
			}
			r.back[e.Landing] = true
		case e.Kind == WorkReleased:
			delete(r.back, e.Landing)
		case e.Kind == WorkHandedOver:
			delete(r.over, e.Landing)
		case e.Kind == WorkWithdrawn, e.Kind == WorkDropped, e.Kind == WorkGone:
			if r.over == nil {
				r.over = map[string]bool{}
			}
			r.over[e.Landing] = true
		}
	}
}

// cameBack says whether this process wrote down that a landing ended with work handed back.
func (r *recorder) cameBack(landing string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.back[landing]
}

// startRecording makes t write down what it does, until the returned function is called.
// Trouble with that is worth a mention, but never stops the work.
func (t *Trib) startRecording(ctx context.Context, branch string) (stop func()) {
	return t.startRecordingAs(ctx, branch, nil)
}

// startRecordingAs is that for a trib watch, which speaks for the reports.
func (t *Trib) startRecordingAs(ctx context.Context, branch string, w *Writer) (stop func()) {
	r := newRecorder(t.repo, branch)
	r.log.writer = w
	t.events = r
	quit, done := make(chan struct{}), make(chan struct{})
	complained := false
	send := func(ctx context.Context) bool {
		err := r.flush(ctx, nil)
		if err != nil && ctx.Err() == nil && !complained {
			fmt.Fprintf(t.out, "couldn't write down what happened: %v\n", err)
		}
		complained = err != nil
		t.page.tell()
		return err == nil
	}
	go func() {
		defer close(done)
		var sent time.Time
		wait := between
		look := time.NewTicker(5 * time.Second)
		defer look.Stop()
		for {
			select {
			case <-r.wake:
			case <-look.C:
				if !r.disturbed() {
					continue
				}
			case <-quit:
				return
			}
			select {
			case <-time.After(max(settle, wait-time.Since(sent))):
			case <-quit:
				return
			}
			if send(ctx) {
				wait = between
			} else {
				wait = min(wait*2, time.Minute)
				r.poke()
			}
			sent = time.Now()
		}
	}()
	return func() {
		close(quit)
		<-done
		last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		send(last)
	}
}

func (r *recorder) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

type requestCheck struct {
	id           RequestID
	stage, check string
}

// Compare inputs across regroupings, including work that wasn't first in a batch.
// These observations can explain a rerun but can never authorize skipping one.
func (r *recorder) landingCheck(e Event, work []Request, key EvidenceKey) {
	if r == nil {
		return
	}
	if key != "" {
		r.mu.Lock()
		for _, q := range work {
			id := requestCheck{q.id(), e.Stage, e.Check}
			switch e.Kind {
			case CheckStarted:
				if prev := r.previous[id]; e.Why == "" && prev != "" {
					e.Why = "check inputs changed since " + q.Branch + " passed"
					if prev == key {
						e.Why = "no reusable pass for the same inputs that passed with " + q.Branch
					}
				}
			case CheckPassed, CheckSkipped:
				if r.previous == nil || len(r.previous) >= maxPending {
					r.previous = make(map[requestCheck]EvidenceKey)
				}
				r.previous[id] = key
			}
		}
		r.mu.Unlock()
	}
	r.record(e)
}
