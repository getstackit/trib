package main

import (
	"testing"
	"time"
)

func TestSummary(t *testing.T) {
	start := time.Now()
	r := summarize([]event{
		{Action: "start", Time: start},
		{Action: "cont", Test: "a/b", Time: start.Add(time.Second)},
		{Action: "cont", Test: "c", Time: start.Add(2 * time.Second)},
		{Action: "pass", Test: "a", Elapsed: 4},
		{Action: "pass", Test: "b", Elapsed: 1},
		{Action: "pass", Test: "c", Elapsed: 3},
		{Action: "pass", Test: "d", Elapsed: 2},
		{Action: "pass", Test: "e"},
		{Action: "pass", Elapsed: 10},
	})
	if r.serial != "2.00s" || names(r.longest) != "a (4.00s), c (3.00s), d (2.00s)" || names(r.last) != "b (1.00s), c (3.00s), d (2.00s)" {
		t.Fatal(r)
	}
}
