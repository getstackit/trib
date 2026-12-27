package engine

import "testing"

func TestReportAfterLanding(t *testing.T) {
	active := &ActiveBatch{Checking: batchStart{Request: "first"}, With: []RequestID{"second"}, Run: Run{ID: "run"}}
	for _, tc := range []struct {
		name     string
		checking *ActiveBatch
		work     []Request
		preserve bool
	}{
		{"whole batch", active, []Request{{marker: "second"}, {marker: "first"}}, false},
		{"overtaking", active, []Request{{marker: "other"}}, true},
		{"new request for same tip", active, []Request{{SHA: "first", marker: "retry"}}, true},
		{"watcher-generated request", active, []Request{{SHA: "first"}}, false},
		{"no active batch", nil, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := QueueReport{ActiveBatch: tc.checking, Error: "previous error"}
			got := original.afterLanding(tc.work)
			if got.Error != "" {
				t.Fatal(got.Error)
			}
			if tc.preserve {
				if got.ActiveBatch != active || len(got.With) != 1 || got.With[0] != "second" {
					t.Fatalf("lost batch: %+v", got)
				}
			} else if got.ActiveBatch != nil {
				t.Fatalf("stale batch: %+v", got)
			}
			if original.ActiveBatch != tc.checking || original.Error == "" {
				t.Fatal("changed the live report before publishing")
			}
		})
	}
}
