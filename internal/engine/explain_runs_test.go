package engine

import (
	"reflect"
	"testing"
	"time"
)

func TestRunsOnTheSameFiles(t *testing.T) {
	at := func(minutes int) time.Time { return time.Date(2027, 1, 2, 3, minutes, 0, 0, time.UTC) }
	c := CheckTests{Name: "page", Tests: []TestRecord{
		{Name: "b", Failures: []TestFailure{
			{Time: at(8), Key: "here", Commit: "work", Seconds: 326},
			{Time: at(3), Key: "here", Commit: "work", Seconds: 577},
		}, Runs: []TestRun{
			{Key: "before", Time: at(0), CheckSeconds: 100},
			{Key: "here", Time: at(3), CheckSeconds: 577, Failed: true},
			{Key: "here", Time: at(8), CheckSeconds: 326, Failed: true},
			{Key: "here", Time: at(50), CheckSeconds: 180},
		}},
		{Name: "a", Failures: []TestFailure{
			{Time: at(3), Key: "here", Commit: "work", Seconds: 577},
			{Time: at(2), Key: "elsewhere", Commit: "other", Seconds: 90},
		}},
		{Name: "muted", Failures: []TestFailure{{Time: at(50), Key: "here", Commit: "work", Seconds: 180, Let: true}},
			Runs: []TestRun{{Key: "here", Time: at(50), CheckSeconds: 180, Failed: true}}},
	}}
	want := []CheckRun{
		{Time: at(3), Seconds: 577, Tests: []string{"a", "b"}},
		{Time: at(8), Seconds: 326, Tests: []string{"b"}},
		{Time: at(50), Seconds: 180, Passed: true, Tests: []string{"muted"}},
	}
	// The commit that was checked from nothing isn't the one whose files these were.
	disproved := []Disproof{{Check: "other", Commit: "clean", Key: "elsewhere"}, {Check: "page", Commit: "clean", Key: "here"}}
	for commit, known := range map[string][]Disproof{"work": nil, "clean": disproved} {
		runs, usual := c.runsOn(c.failedOn(commit, known))
		if !reflect.DeepEqual(runs, want) || usual != 140 {
			t.Errorf("%s: %+v, usually %v", commit, runs, usual)
		}
	}
	if runs, _ := c.runsOn(c.failedOn("unknown", disproved)); runs != nil {
		t.Errorf("nothing is known about that commit, but it has %+v", runs)
	}
}
