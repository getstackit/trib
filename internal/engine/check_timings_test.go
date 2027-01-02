package engine

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestReadTimings(t *testing.T) {
	got := readTimings(strings.NewReader("bad label 10\npassword=secret 3\nvet -1\nvet 86400001\nlock 0\n" + strings.Repeat("vet 17\n", 50)))
	if len(got) != 32 || got[0] != (phaseTiming{"lock", 0}) || got[1] != (phaseTiming{"vet", 17}) {
		t.Fatal(got)
	}
}

func TestWorkerOverlap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := new(workshop)
		var logs bytes.Buffer
		logger := serviceLogger(&logs, "worker")
		start := func() func() { return w.measure(&SentJob{}, logger) }
		first := start()
		time.Sleep(time.Second)
		second := start()
		time.Sleep(time.Second)
		third := start()
		time.Sleep(time.Second)
		second()
		time.Sleep(time.Second)
		third()
		time.Sleep(time.Second)
		last := start()
		time.Sleep(time.Second)
		first()
		time.Sleep(time.Second)
		last()
		start()()
		rows := json.NewDecoder(&logs)
		for _, want := range []int{2000, 2000, 4000, 1000, 0} {
			var event map[string]any
			if err := rows.Decode(&event); err != nil || event["overlap_ms"] != float64(want) {
				t.Fatalf("want %d ms, got %v (%v)", want, event, err)
			}
		}
	})
}
