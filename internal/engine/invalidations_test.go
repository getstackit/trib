package engine

import (
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

func TestDisproofOutlivesProgress(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "clean failure"
		if legacy {
			name = "from an older watcher"
		}
		t.Run(name, func(t *testing.T) {
			a, b := twoMachines(t)
			a.useGitTransport()
			b.useGitTransport()
			head, c, _ := submitWithProof(t, a)
			wrong := []Disproof{{Check: c.name, Key: c.key, Commit: head}, {Check: c.name, Key: "other", Commit: head}}
			ref := protocol.Live + c.kind
			ctx := t.Context()
			publish := func(report Report) {
				t.Helper()
				if err := a.repo.publish(ctx, ref, asJSON(t, report), true); err != nil {
					t.Fatal(err)
				}
			}
			if legacy {
				publish(Report{Disproved: wrong})
			}
			watcher := func(f *fixture) *Trib {
				t.Helper()
				w := newTrib(f.repo, f.backend, f.out)
				if _, _, err := w.sync(ctx, "main"); err != nil {
					t.Fatal(err)
				}
				w.events = newRecorder(w.repo, "main")
				w.events.log.writer = newWriter()
				w.live = &reporter{events: w.events}
				if err := w.openStage(ctx, c.kind, true); err != nil {
					t.Fatal(err)
				}
				return w
			}
			flush := func(w *Trib) {
				t.Helper()
				if err := w.events.flush(ctx, nil); err != nil {
					t.Fatal(err)
				}
			}
			first := watcher(a)
			if legacy {
				first.live.reset()
			} else {
				first.live.cleaned(CleanCheck{Commit: head}, Timing{}, nil, wrong)
			}
			flush(first)
			publish(Report{Target: head})
			next := watcher(b)
			if !next.disproved(c.kind, c.key) || !b.disproved(c.kind, c.key) {
				t.Fatal("lost the disproof when another run replaced progress")
			}
			first.live.trust(c)
			flush(first)
			if _, _, err := b.sync(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			if !b.disproved(c.kind, c.key) {
				t.Fatal("retiring watcher erased a disproof")
			}
			next.live.trust(c)
			flush(next)
			if _, _, err := a.sync(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			if a.disproved(c.kind, c.key) || !a.disproved(c.kind, "other") {
				t.Fatal("fresh pass should clear only its key")
			}
		})
	}
}

func TestDisproofOutlivesWatcherSilence(t *testing.T) {
	a, b := twoMachines(t)
	onFakeClock(t, func(t *testing.T) {
		ctx := t.Context()
		open := func(f *fixture) *Trib {
			t.Helper()
			w := newTrib(f.repo, f.backend, f.out)
			if _, _, err := w.sync(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			w.events = newRecorder(w.repo, "main")
			w.events.log.writer = newWriter()
			w.live = &reporter{events: w.events}
			if err := w.openStage(ctx, "fast", true); err != nil {
				t.Fatal(err)
			}
			return w
		}
		flush := func(w *Trib) {
			t.Helper()
			if err := w.events.flush(ctx, nil); err != nil {
				t.Fatal(err)
			}
		}

		old := open(a)
		old.live.cleaned(CleanCheck{}, Timing{}, nil, []Disproof{{Key: "first", Time: time.Now()}, {Key: "again", Time: time.Now()}})
		flush(old)
		time.Sleep(time.Second)
		next := open(b)
		next.live.cleaned(CleanCheck{}, Timing{}, nil, []Disproof{{Key: "second", Time: time.Now()}, {Key: "again", Time: time.Now()}})
		flush(next)

		// Both recoveries were for the original failures. They share one publication.
		old.live.trust(plannedCheck{key: "again"})
		old.live.trust(plannedCheck{key: "first"})
		time.Sleep(quietAfter + time.Second)
		flush(old)
		if !old.disproved("fast", "second") {
			t.Error("watcher still trusts a pass disproved in the events it just read")
		}
		restarted := open(b)
		if restarted.disproved("fast", "first") || !restarted.disproved("fast", "again") {
			t.Fatal("must retire the first disproof and preserve the repeated failure")
		}
		if !restarted.disproved("fast", "second") {
			t.Fatal("retiring the first disproof erased the second")
		}
	}, a, b)
}

func TestUnreadableInvalidationsRequireFreshEvidence(t *testing.T) {
	f := newFixture(t)
	for _, data := range []string{"{", "null", "{}"} {
		if err := f.repo.publish(t.Context(), protocol.Disproved+"fast", data, false); err != nil {
			t.Fatal(err)
		}
		if !f.disproved("fast", "key") {
			t.Errorf("accepted evidence with %q", data)
		}
	}
}

// A legacy writer can still add a failure to progress after the stage
// already has an invalidation ref. Its failure has never been retired.
func TestDisproofMigrationAlongsideSavedFailures(t *testing.T) {
	a, b := twoMachines(t)
	onFakeClock(t, func(t *testing.T) {
		first := traceWatcher(t, a, "fast")
		first.live.cleaned(CleanCheck{}, Timing{}, nil, []Disproof{{Key: "saved", Time: time.Now()}})
		flushTrace(t, first)
		time.Sleep(time.Second)
		progress := Report{Disproved: []Disproof{{Key: "legacy", Time: time.Now()}}}
		replace := func(rep Report) {
			t.Helper()
			if err := a.repo.publish(t.Context(), protocol.Live+"fast", asJSON(t, rep), true); err != nil {
				t.Fatal(err)
			}
		}
		replace(progress)
		next := traceWatcher(t, b, "fast")
		next.live.trust(plannedCheck{key: "saved"})
		flushTrace(t, next)
		replace(Report{})
		time.Sleep(time.Second)
		reader := traceWatcher(t, a, "fast")
		if reader.disproved("fast", "saved") || !reader.disproved("fast", "legacy") {
			t.Fatal("expected only the legacy failure after migration and recovery")
		}
	}, a, b)
}
