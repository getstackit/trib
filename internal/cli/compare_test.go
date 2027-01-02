package cli

import (
	"github.com/getstackit/trib/internal/engine"
	"strings"
	"testing"
	"time"
)

func TestCompareRuns(t *testing.T) {
	at := time.Now()
	events := []engine.Event{
		{Run: "a", Kind: engine.RunStarted, Time: at},
		{Run: "b", Kind: engine.RunStarted, Time: at},
		{Run: "a", Kind: engine.CheckStarted, Check: "test", Worker: "worker", Time: at.Add(time.Second)},
		{Run: "a", Kind: engine.CheckFailed, Check: "test", Seconds: 2},
		{Run: "a", Kind: engine.CheckPassed, Check: "test", Seconds: 1},
		{Run: "b", Kind: engine.CheckSkipped, Check: "test"},
		{Run: "a", Kind: engine.WorkLanded, Time: at.Add(4 * time.Second), Seconds: 8},
		{Run: "b", Kind: engine.RunEnded, State: "passed", Time: at.Add(time.Second)},
	}
	for _, json := range []bool{true, false} {
		var out strings.Builder
		if err := compareRuns(&out, events, []string{"a", "b"}, json); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"-3", "worker", "reused"} {
			if !strings.Contains(out.String(), s) {
				t.Fatal(out.String())
			}
		}
	}
	if _, err := runCosts(events[1:], "a"); err == nil {
		t.Fatal("accepted missing start")
	}
	if _, err := runCosts(events, "absent"); err == nil {
		t.Fatal("accepted missing run")
	}
}
