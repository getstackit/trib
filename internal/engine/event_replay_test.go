package engine

import (
	"math"
	"reflect"
	"testing"
)

func TestInvalidEventListEdits(t *testing.T) {
	for _, e := range []edit{
		{At: []any{0.5}},
		{At: []any{1e30}},
		{Splice: &splice{From: 1, Cut: math.MaxInt}},
	} {
		if _, err := e.make([]any{"only"}); err == nil {
			t.Errorf("accepted invalid list edit %+v", e)
		}
	}
}

func TestReplayKeepsVisibleEventsAfterLastReset(t *testing.T) {
	h := newEventHistory()
	if err := h.take([]Event{{N: 5, Kind: WorkLanded}}); err != nil {
		t.Fatal(err)
	}
	before := h.events
	batch := []Event{
		{N: 6, Kind: CheckStarted},
		{N: 1, Kind: Noted},
		{N: 2, Kind: WorkPushed},
		{N: 3, Kind: Noted},
		{N: 4, Kind: WorkLanded},
	}
	if err := h.take(batch); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.events, []Event{batch[2], batch[4]}) || h.since != 4 {
		t.Fatalf("after reset: %v, since %d", h.events, h.since)
	}
	if before[0].N != 5 {
		t.Fatal("replay changed an earlier reader's events")
	}
}

// Reports must agree whether a reader catches up one commit at a time or all at once.
func FuzzEventReplay(f *testing.F) {
	f.Add(`[{"n":1,"changes":{"q":[{"to":["a"]}]}}]`, `[{"n":2,"changes":{"q":[{"at":[0],"to":"b"}]}}]`)
	f.Add(`[{"n":5,"kind":"unknown"}]`, `[{"n":1,"kind":"noted"}]`)
	f.Fuzz(func(t *testing.T, a, b string) {
		batch, err := parseEvents([]string{a, b})
		if err != nil {
			return
		}
		all, one := newEventHistory(), newEventHistory()
		err = all.take(batch)
		for _, data := range []string{a, b} {
			events, parseErr := parseEvents([]string{data})
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			if applyErr := one.take(events); applyErr != nil {
				if err == nil {
					t.Fatalf("only incremental replay failed: %v", applyErr)
				}
				return
			}
		}
		if err != nil || all.last != one.last || !reflect.DeepEqual(all.state, one.state) {
			t.Fatalf("batch state %v, incremental state %v, error %v", all.state, one.state, err)
		}
	})
}

func TestParseEventBatches(t *testing.T) {
	events, err := parseEvents([]string{`[]`, `[{"n":1},{"n":2}]`, `[]`, `[{"n":3}]`})
	if err != nil || !reflect.DeepEqual(events, []Event{{N: 1}, {N: 2}, {N: 3}}) {
		t.Fatalf("batch order: %v, %v", events, err)
	}
	if partial, err := parseEvents([]string{`[{"n":1}]`, `[`, `[{"n":3}]`}); err == nil || partial != nil {
		t.Fatalf("partial replay: %v, %v", partial, err)
	}
}

func TestParseEventBatchSizeHints(t *testing.T) {
	for _, data := range [][]string{
		{`[{"n":1}]`, `[{"kind":"unknown","n":2},{ "n":3 }]`, `[{"n":4}]`},
		{`[{"n":1,"extra":{"n":9}}]`, `null`, `[{"n":2,"kind":"unknown"},{"n":3}]`, `[{"n":4}]`},
	} {
		got, err := parseEvents(data)
		want := []Event{{N: 1}, {N: 2, Kind: "unknown"}, {N: 3}, {N: 4}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("parseEvents(%q) = %v, %v", data, got, err)
		}
	}
}

func TestShortenWithFewVisibleEvents(t *testing.T) {
	log := newEventLog(Repo{}, "main")
	log.mu.Lock()
	defer log.mu.Unlock()
	log.events = []Event{{N: 1, Kind: WorkLanded}}
	batch := []Event{
		{N: 2, Kind: Noted},
		{N: 3, Kind: CheckStarted, Changes: map[string][]edit{"q": {{To: "running"}}}},
		{N: 4, Kind: Noted},
	}
	got := log.shorten(batch, state{"q": "running"})
	want := []Event{{N: 1, Kind: WorkLanded}, {N: 3, Kind: CheckStarted}}
	if len(got) != 3 || !reflect.DeepEqual(got[:2], want) || got[2].N != 5 || got[2].Kind != Noted {
		t.Fatalf("short history: %v", got)
	}
}
