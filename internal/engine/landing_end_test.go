package engine

import (
	"context"
	"testing"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// Every landing ends in the events, also if nothing came of it.
func TestEveryLandingEnds(t *testing.T) {
	for name, test := range map[string]struct {
		change func(a, b *fixture)
		kind   EventKind
		why    string
	}{
		"handed over again": {func(a, b *fixture) {
			if err := a.Land(context.Background(), "main", LandOptions{Title: "a better one", Wait: WaitOptions{NoWait: true}}); err != nil {
				a.t.Fatal(err)
			}
		}, WorkWithdrawn, "it was handed over again"},
		"changed and handed over again": {func(a, b *fixture) {
			a.git("commit", "-q", "--amend", "-m", "something else")
			a.git("push", "-q", "--force", "origin", "work")
			a.handOver()
		}, WorkWithdrawn, "it was handed over again"},
		"changed": {func(a, b *fixture) {
			a.git("commit", "-q", "--amend", "-m", "something else")
			a.git("push", "-q", "--force", "origin", "work")
		}, WorkWithdrawn, "its branch changed"},
		"dropped": {func(a, b *fixture) {
			if err := a.Drop(context.Background(), "main"); err != nil {
				a.t.Fatal(err)
			}
		}, WorkDropped, ""},
		"deleted":             {func(a, b *fixture) { a.git("push", "-q", "origin", ":work") }, WorkGone, branchDeleted},
		"landed without trib": {func(a, b *fixture) { a.git("push", "-q", "origin", "work:main") }, WorkGone, "main has all of it"},
		"goes on":             {func(a, b *fixture) { a.more("two"); a.git("push", "-q", "origin", "work") }, "", ""},
		"landed":              {func(a, b *fixture) { b.mustTick() }, WorkLanded, ""},
	} {
		t.Run(name, func(t *testing.T) {
			a, b := twoMachines(t)
			b.letsGoOn()
			o := &observer{Trib: b.Trib, branch: "main"}
			known := newKnownWork()
			look := func() []Event {
				t.Helper()
				b.queued() // fetches
				events, err := o.news(known)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range events {
					known.take(e)
				}
				return events
			}
			look()
			a.work("work", "one", "")
			a.handOver()
			look()
			if len(known.Landings) != 1 {
				t.Fatalf("landings = %v", known.Landings)
			}
			var landing string
			for landing = range known.Landings {
			}
			test.change(a, b)
			var ends []Event
			for _, e := range look() {
				if e.Landing == landing {
					ends = append(ends, e)
				}
			}
			if test.kind == "" {
				if len(ends) != 0 || known.Landings[landing].Branch != "work" {
					t.Errorf("it ended with %+v", ends)
				}
				return
			}
			if len(ends) != 1 || ends[0].Kind != test.kind || ends[0].Why != test.why {
				t.Fatalf("it ended with %+v, want %s: %s", ends, test.kind, test.why)
			}
			if _, open := known.Landings[landing]; open {
				t.Error("it is still open")
			}
			for _, e := range look() {
				t.Errorf("then %s", e)
			}
		})
	}
}

// What the lander handed back has ended, so replacing it isn't another end.
func TestWorkThatCameBackIsNotWithdrawn(t *testing.T) {
	a, b := twoMachines(t)
	onFakeClock(t, func(t *testing.T) {
		b.watch()
		a.work("work", "broken", "")
		if err := a.land(); err == nil {
			t.Fatal("it landed")
		}
		a.git("rm", "-q", "broken")
		a.more("fixed")
		if err := a.land(); err != nil {
			t.Fatalf("%v\n%s", err, b.out)
		}
		eventually(t, "the landing is written down", func() bool { return inOrder(a.happened(), "work-returned work", "work-landed work") })
		events, err := a.Events("main")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if e.Kind == WorkWithdrawn {
				t.Errorf("%s", e)
			}
		}
	}, a, b)
}

// Work that waited goes on with its landing, but what trib puts back by itself has none.
func TestOnlyWorkThatWasHandedOverHasAnOpenLanding(t *testing.T) {
	known := newKnownWork()
	known.take(Event{Kind: WorkHandedOver, Branch: "work", Commit: "c1", Landing: "l1"})
	known.take(Event{Kind: WorkReturned, Branch: "work", Commit: "c1", Landing: "l1"})
	if len(known.Landings) != 0 {
		t.Errorf("landings = %v after it came back", known.Landings)
	}
	known.take(Event{Kind: WorkReleased, Branch: "work", Commit: "c1", Landing: "l1"})
	known.take(Event{Kind: WorkHeld, Branch: "put-back-c0", Commit: "c2", Landing: "c2"})
	known.take(Event{Kind: WorkReleased, Branch: "put-back-c0", Commit: "c2", Landing: "c2"})
	if len(known.Landings) != 1 || known.Landings["l1"].Branch != "work" {
		t.Errorf("landings = %v", known.Landings)
	}
}

// The lander looks at the queue less often than the observer, so it can let go of work that
// is no longer there.
func TestWorkThatIsGoneIsNotOpenedAgain(t *testing.T) {
	_, b := twoMachines(t)
	r := newRecorder(b.repo, "main")
	work := func(kind EventKind) Event { return Event{Kind: kind, Branch: "work", Commit: "c1", Landing: "l1"} }
	r.record(work(WorkHandedOver), work(WorkHeld), work(WorkWithdrawn))
	if err := r.flush(t.Context(), git.Transaction{}, work(WorkReleased)); err != nil {
		t.Fatal(err)
	}
	known, err := newEventLog(b.repo, "main").knownWork()
	if err != nil {
		t.Fatal(err)
	}
	if len(known.Landings) != 0 {
		t.Errorf("still open: %v", known.Landings)
	}
}

// The author of the work needn't be who hands it over.
func TestEventsSayWhoDidIt(t *testing.T) {
	a, b := twoMachines(t)
	o := &observer{Trib: b.Trib, branch: "main"}
	a.work("work", "one", "")
	a.git("commit", "-q", "--amend", "--author", "Ann <ann@example.org>", "-m", "add one")
	a.git("push", "-q", "origin", "work")
	git := a.git("log", "-1", "--format=%cn")
	for _, by := range []struct {
		says  Makers
		actor string
	}{
		{Makers{}, git},
		{Makers{Agents: []Agent{{"reviewer", "7"}}}, git},
		{Makers{Person: "Bo", Agents: []Agent{{"reviewer", "7"}}}, "Bo"},
	} {
		request, err := a.repo.emptyCommit(t.Context(), "work", by.says.message("add one\n\n"))
		if err != nil {
			t.Fatal(err)
		}
		a.git("push", "-q", "--force", "origin", request+":"+protocol.RequestPrefix("main")+"work")
		b.queued()
		events, err := o.changed(map[string]string{}, map[string]string{}, map[string]openLanding{}, a.remoteMain(), false)
		if err != nil || len(events) != 1 {
			t.Fatalf("events = %v, %v", events, err)
		}
		e := events[0]
		if e.Kind != WorkHandedOver || e.By != "Ann" || e.Actor != by.actor {
			t.Errorf("%s by %q, whose work is by %q, want %q", e.Kind, e.Actor, e.By, by.actor)
		}
		if len(by.says.Agents) == 0 && e.Agent != nil || len(by.says.Agents) > 0 && (e.Agent == nil || *e.Agent != by.says.Agents[0]) {
			t.Errorf("agent = %+v, want %+v", e.Agent, by.says.Agents)
		}
	}
	if err := a.Drop(t.Context(), "main"); err != nil {
		t.Fatal(err)
	}
	b.queued()
	events, err := o.changed(map[string]string{}, map[string]string{}, map[string]openLanding{}, a.remoteMain(), false)
	if err != nil || len(events) == 0 || events[len(events)-1].Kind != WorkDropped || events[len(events)-1].Actor == "" {
		t.Errorf("events = %+v, %v", events, err)
	}
}
