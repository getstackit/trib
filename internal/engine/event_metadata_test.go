package engine

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// Replay the wire shape read by a compactor predating both new fields.
// It only preserves the full state of each report and the writer identity.
func legacyRoot(t *testing.T, batch []Event, at time.Time) Event {
	t.Helper()
	data, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	type oldWriter struct {
		ID    string
		Began time.Time
	}
	var old []struct {
		Changes map[string][]edit
		Writers map[string]oldWriter
	}
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	reports := state{}
	root := Event{Kind: Noted, N: batch[len(batch)-1].N + 2, Time: at, Known: newKnownWork(), Writers: map[string]Writer{}}
	for _, e := range old {
		for name, changes := range e.Changes {
			for _, change := range changes {
				value, err := change.make(reports[name])
				if err != nil {
					t.Fatal(err)
				}
				reports[name] = value
			}
		}
		for name, w := range e.Writers {
			root.Writers[name] = Writer{ID: w.ID, Began: w.Began}
		}
	}
	root.Changes = map[string][]edit{}
	for key, value := range reports {
		root.Changes[key] = []edit{{To: value}}
	}
	return root
}

func TestLegacyCompactor(t *testing.T) {
	at := time.Now().UTC().Truncate(time.Millisecond)
	for _, accepted := range []bool{false, true} {
		r := newRecorder(Repo{}, "main")
		l := r.log
		l.mu.Lock()
		batch := []Event{{N: 1, Time: at, Writers: map[string]Writer{"queue/main": {ID: "watch"}}}, {N: 2, Time: at.Add(time.Second), Changes: map[string][]edit{"queue/main": {{To: "waiting"}}}}}
		l.stamp(batch)
		l.attempted(&publication{batch: batch}, []Event{{once: 42}})
		if !accepted {
			newRecorder(Repo{}, "main").log.stamp(batch)
			delete(batch[1].Changes, receiptKey+l.sender)
		}
		root := legacyRoot(t, batch, at.Add(time.Hour))
		root = legacyRoot(t, []Event{root}, at.Add(2*time.Hour))
		if err := l.take([]Event{root}); err != nil {
			t.Fatal(err)
		}
		l.tip = "cut"
		if err := l.settleAttempts(); err != nil {
			t.Fatal(err)
		}
		if l.written[42] != accepted || len(l.unsure) != 0 {
			t.Fatalf("accepted %t, settled %v", accepted, l.written)
		}
		if !l.heard["queue/main"].at.Equal(batch[1].Time) {
			t.Fatal("old compactor renewed a silent writer")
		}
		l.mu.Unlock()
	}
}

func TestReceiptRetention(t *testing.T) {
	l := newRecorder(Repo{}, "main").log
	l.mu.Lock()
	defer l.mu.Unlock()
	l.metadata = map[string]string{}
	for i := 1; i <= 3*keepEvents; i++ {
		l.metadata[fmt.Sprintf("%s%d", receiptKey, i)] = fmt.Sprintf("%d 1", i)
	}
	l.receipts = map[string]int64{"old": 3}
	root := l.shorten([]Event{{N: 3 * keepEvents}}, state{})
	fresh := newEventHistory()
	if err := fresh.take(root); err != nil {
		t.Fatal(err)
	}
	limit := int64(2*keepEvents + 1)
	if len(fresh.metadata) != keepEvents || sequence(fresh.metadata[expiredKey]) != limit || fresh.receipts["old"] != 3 {
		t.Fatalf("wrong receipt window: %d, %v", len(fresh.metadata), fresh.metadata[expiredKey])
	}
	l.eventHistory = fresh
	l.tip = "cut"
	l.unsure = []sentEvents{{last: limit, receipt: "expired", once: []int64{1}}}
	if err := l.settleAttempts(); err == nil || len(l.unsure) != 1 || l.written[1] {
		t.Fatal("guessed a lost outcome")
	}
	l.unsure = []sentEvents{{last: limit + 1, receipt: "rejected", once: []int64{2}}}
	if err := l.settleAttempts(); err != nil || len(l.unsure) != 0 || l.written[2] {
		t.Fatal("rejected retry inside retention did not resolve")
	}
}
