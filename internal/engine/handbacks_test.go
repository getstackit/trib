package engine

import (
	"reflect"
	"testing"
)

func TestBottlenecksCountHandBacks(t *testing.T) {
	d := &day{}
	back := func(m float64, landing string, e Event) {
		e.Kind, e.Landing = WorkReturned, landing
		d.add(m, e)
	}
	back(0, "before", Event{Reason: ReasonConflict, Files: []string{"old"}})
	d.checked(1, runLanded, []string{"a"}, []checkJob{job("test", 1)})
	back(3, "b", Event{Reason: ReasonConflict, Files: []string{"page.css", "a, b.js"}})
	back(4, "c", Event{Reason: ReasonConflict, Why: "conflicts with main at 0b49d760 in page.css, stream.js. It was built on b. If that changed since, restack this"})
	back(5, "d", Event{Reason: ReasonConflict, Why: "it shares no history with main"})
	back(6, "e", Event{Reason: ReasonCheckFailed, Checks: []string{"test"}, Why: "test failed in main"})
	back(7, "f", Event{Reason: ReasonChangesRequested, Why: "ann asked for changes"})
	back(8, "f", Event{Reason: ReasonChangesRequested, Why: "ann and bo asked for changes"})

	want := &HandBacks{Returned: 5, Landed: 1, Reasons: []HandBack{
		{Reason: ReasonConflict, Count: 3, Files: []Tally{{"page.css", 2}, {"a, b.js", 1}, {"stream.js", 1}}},
		{Reason: ReasonChangesRequested, Count: 1},
		{Reason: ReasonCheckFailed, Count: 1, Checks: []Tally{{"test", 1}}},
	}}
	if got := d.bottlenecks(t, nil, BottleneckOptions{From: minute(1)}).HandBacks; !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
	// Nothing landed since then, but work still came back.
	if b := d.bottlenecks(t, nil, BottleneckOptions{From: minute(6)}); b.Runs != 0 || b.HandBacks == nil || b.HandBacks.Returned != 2 {
		t.Errorf("%+v", b.HandBacks)
	}
	if b := d.bottlenecks(t, nil, BottleneckOptions{From: minute(9)}); b.HandBacks != nil {
		t.Errorf("%+v", b.HandBacks)
	}
}

func TestConflictingFilesWithoutQuotes(t *testing.T) {
	got := conflictingFiles{"page.css", `"caf\303\251 \"x\".js"`}.paths()
	if want := []string{"page.css", `café "x".js`}; !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}
