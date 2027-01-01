package engine

import (
	"slices"
	"strings"
	"testing"
)

// Lose the watcher first between division and dispatch, then with both
// halves in flight. New arrivals must not rebuild the original failed batch.
func TestRestartDuringSplit(t *testing.T) {
	a, b, _, waiting := grouping(t, parts, "web/broken", "web/b", "web/c", "web/d")
	watcher := func(backend Backend) *lander {
		l := &lander{Trib: newTrib(b.repo, backend, b.out), branch: "main", stage: "fast"}
		l.events = newRecorder(b.repo, "main")
		l.groups = &groups{lander: l, ctx: t.Context(), most: 2, done: make(bell, 1)}
		t.Cleanup(l.groups.drop)
		ref, _, err := l.sync(t.Context(), "main")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = l.turn(t.Context(), ref); err != nil {
			t.Fatal(err)
		}
		return l
	}
	first := watcher(b.backend)
	if len(first.groups.split) != 2 {
		t.Fatalf("no split: %+v, %s", first.report.Isolation, b.out)
	}
	a.work("later", "web/later", "ok")
	a.handOver()
	for i := range 2 {
		next := watcher(endlessBackend{})
		if len(next.groups.running) != 2 {
			t.Fatalf("restart %d: running %d, %s", i, len(next.groups.running), b.out)
		}
		for j, r := range next.groups.running {
			if !slices.Equal(batchIDs(r.work), batchIDs(waiting[2*j:2*j+2])) || !slices.Equal(names(r.checks), []string{"web"}) || r.run.From == "" {
				t.Fatalf("restart %d: group %d had %v, checks %v, run %+v", i, j, batchIDs(r.work), names(r.checks), r.run)
			}
		}
		next.groups.shutdown()
	}
	// Finish with real checks and verify that an interrupted investigation
	// cannot let the broken request through or strand the late arrival.
	b.together = 2
	stop := b.watch()
	defer stop()
	patiently(t, "the broken request comes back and the others land", func() bool {
		return a.request("work-0").State == QueueStateReturned && len(a.queued().Requests) == 1
	})
	landed := strings.Fields(a.landed())
	slices.Sort(landed)
	if !slices.Equal(landed, []string{"later", "work-1", "work-2", "work-3"}) {
		t.Fatalf("landed %v", landed)
	}
}

func TestRestoreIsolationMatchesHandovers(t *testing.T) {
	work := []Request{{marker: "old", SHA: "a"}, {marker: "same", SHA: "b"}, {marker: "cleared", SHA: "c"}}
	l := &lander{}
	l.about, _ = l.report.reconcile(slices.Clone(work))
	l.batch.setSearch(batchSearch{from: "first", size: 3, suspects: []string{"a", "b"}, cleared: []string{"c"}, failed: []EvidenceKey{"never-confirm"}})
	saved := l.isolation("base")
	work[0].marker = "new"
	next := &lander{resumeSplit: saved}
	next.restoreIsolation("base", work)
	s := next.batch.search()
	if s.from != "first" || !slices.Equal(s.suspects, []string{"b"}) || !slices.Equal(s.cleared, []string{"c"}) || len(s.failed) > 0 {
		t.Fatalf("restored %+v", s)
	}
	changed := &lander{resumeSplit: saved}
	changed.restoreIsolation("different", work)
	if changed.batch.search().active() {
		t.Fatal("reused a split on another base")
	}
}

func TestIsolationUsesCurrentPolicy(t *testing.T) {
	work := []Request{{marker: "m1", SHA: "a"}, {marker: "m2", SHA: "b"}, {marker: "m3", SHA: "c"}, {marker: "new", SHA: "d"}}
	p := &isolationPlan{Base: "base", Ready: []RequestID{"m1"}, Parts: []isolationPart{{Requests: []RequestID{"m2", "m3"}, From: "failed"}}}
	l := &lander{resumeSplit: p}
	l.report.Risks = map[string]Risk{"b": {Alone: true}}
	l.restoreIsolation("base", work)
	s := l.batch.search()
	if s.from != "failed" || !slices.Equal(s.cleared, []string{"a"}) || !slices.Equal(s.suspects, []string{"c"}) {
		t.Fatalf("serial fallback %+v", s)
	}
	l.batch.recovery = brokenTarget{head: "base", from: "failed"}
	next := &lander{resumeSplit: l.isolation("base")}
	next.restoreIsolation("base", work)
	if !next.batch.isolating("base") || len(next.batch.choose("base", work, nil)) != 1 {
		t.Fatal("combined work on a broken base")
	}
}
