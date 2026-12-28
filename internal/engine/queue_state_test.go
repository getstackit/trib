package engine

import (
	"encoding/json"
	"testing"
	"time"
)

func TestQueueVerdictPrecedence(t *testing.T) {
	now := time.Unix(100, 0)
	report := QueueReport{
		Returned: []Verdict{{Request: "failed", Why: "failure", Log: "output", Checks: []string{"test"}}},
		Held:     []Verdict{{Request: "failed"}, {Request: "held", Why: "wait"}},
		Behind:   []Verdict{{Request: "held"}, {Request: "child", BlockedBy: "parent", Restack: true}, {Request: "refused", Refused: true}},
		ActiveBatch: &ActiveBatch{Checking: batchStart{Request: "first", Time: now},
			With: []RequestID{"second", "failed", "held", "child", "refused"}},
	}
	for id, want := range map[RequestID]QueueState{
		"first": QueueStateChecking, "second": QueueStateChecking, "failed": QueueStateReturned,
		"held": QueueStateHeld, "child": QueueStateHeld, "refused": QueueStateReturned, "retry": QueueStateWaiting,
	} {
		q := Request{SHA: "failed", marker: id, State: QueueStateWaiting}
		report.applyVerdict(&q)
		if q.State != want {
			t.Errorf("%s: got %s, want %s", id, q.State, want)
		}
		if want == QueueStateChecking && q.Since != now {
			t.Errorf("batch start: %+v", q)
		}
		if id == "child" && (!q.Restack || q.BlockedBy != "parent") {
			t.Errorf("dependency: %+v", q)
		}
		if id == "held" && q.Why != "wait" {
			t.Errorf("hold: %+v", q)
		}
		if id == "failed" && (q.Log != "output" || q.Why != "failure" || len(q.Checks) != 1) {
			t.Errorf("return: %+v", q)
		}
	}
}

func TestRequestIDsStayStringsOnTheWire(t *testing.T) {
	const previous = `{"gateWait":{"retry":1000},"checking":{"request":"retry"},"with":["other"]}`
	var report QueueReport
	if err := json.Unmarshal([]byte(previous), &report); err != nil {
		t.Fatal(err)
	}
	if report.ActiveBatch == nil || report.Checking.Request != "retry" || report.GateWait["retry"] != time.Microsecond || len(report.With) != 1 || report.With[0] != "other" {
		t.Fatalf("decoded %+v", report)
	}
	data, err := json.Marshal(report.With)
	if err != nil || string(data) != `["other"]` {
		t.Fatalf("encoded %s, %v", data, err)
	}
}

func TestActiveBatchWireFormat(t *testing.T) {
	const current = `{"checking":{"request":"first","time":"1970-01-01T00:00:01Z"},"with":["second"],"run":{"id":"test","base":"main"}}`
	work := []Request{{marker: "first"}, {marker: "second"}}
	r := QueueReport{ActiveBatch: checkingBatch(work, time.Unix(1, 0).UTC(), Run{ID: "test", Base: "main"})}
	if data, err := json.Marshal(r); err != nil || string(data) != current {
		t.Fatalf("encoded %s, %v", data, err)
	}
	for _, idle := range []string{`{}`, `{"checking":null}`, `{"with":["second"],"run":{"id":"orphan"}}`} {
		if err := json.Unmarshal([]byte(current), &r); err != nil || !r.checking("second") || r.Run.ID != "test" {
			t.Fatalf("reading current batch: %+v, %v", r, err)
		}
		if err := json.Unmarshal([]byte(idle), &r); err != nil || r.ActiveBatch != nil {
			t.Fatalf("kept stale batch for %s: %+v, %v", idle, r.ActiveBatch, err)
		}
		if data, err := json.Marshal(r); err != nil || string(data) != "{}" {
			t.Fatalf("idle report: %s, %v", data, err)
		}
	}
}
