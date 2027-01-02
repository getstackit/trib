package engine

import (
	"errors"
	"testing"
	"time"
)

// The old watcher has prepared a protected write before losing contact.
// A new watcher on a fast clock claims the queue on the other side.
func TestPartitionedWatcher(t *testing.T) {
	a, b := twoMachines(t)
	onFakeClock(t, func(t *testing.T) {
		ctx := t.Context()
		older, newer := asWatch(a, time.Hour), asWatch(b, 0)
		name := "queue/main"
		report := changing(nil, name, []byte("{\"batch\":8}"))
		report[0].must = true
		older.log.mu.Lock()
		prepared, err := older.log.preparePublication(ctx, follow(nil, report), nil, map[string]string{})
		older.log.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		if err := newer.flush(ctx, nil, Event{Time: time.Now().Add(time.Hour), Kind: Noted, claims: name}); err != nil {
			t.Fatal(err)
		}
		if err := older.log.pushPublication(ctx, prepared.tx, false); err == nil {
			t.Fatal("delayed push beat newer lease")
		}
		if err := older.flush(ctx, nil, report...); !errors.Is(err, errTakenOver) {
			t.Fatalf("owner after reconnect: %v", err)
		}
		time.Sleep(quietAfter - time.Second)
		newer.log.since = 2 * keepEvents
		if err := newer.flush(ctx, nil, Event{Kind: "other"}); err != nil {
			t.Fatal(err)
		}
		if err := a.repo.fetchEvents(ctx, older.log.ref); err != nil {
			t.Fatal(err)
		}
		if !older.takenOver(name) {
			t.Fatal("failed to protect active owner")
		}
		time.Sleep(2 * time.Second)
		if err := older.flush(ctx, nil, report...); err != nil {
			t.Fatalf("silent owner still blocks progress: %v", err)
		}
	}, a, b)
}
