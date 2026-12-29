package engine

import (
	"testing"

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
