package server

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/engine"
)

// related.test.mjs runs the same cases on what the page does by itself.
func TestEventsOfWhatPeoplePicked(t *testing.T) {
	text, err := os.ReadFile("../ui/test/related.cases.mjs")
	if err != nil {
		t.Fatal(err)
	}
	_, data, ok := strings.Cut(string(text), "export default ")
	if !ok {
		t.Fatal("related.cases.mjs has no cases")
	}
	var logs []struct {
		Name   string
		Events []pageEvent // oldest first
		Cases  []struct {
			About map[string]string
			Want  []int64
		}
	}
	if err := json.Unmarshal([]byte(data), &logs); err != nil {
		t.Fatal(err)
	}
	for _, log := range logs {
		var events []engine.Event
		for _, e := range log.Events {
			events = append(events, e.Event)
		}
		for i, of := range grouped(events) {
			if !slices.Equal(of, log.Events[i].Of) {
				t.Errorf("%s: event %d belongs to %q, but the cases say %q", log.Name, events[i].N, of, log.Events[i].Of)
			}
		}
		for _, c := range log.Cases {
			var got []int64
			for _, e := range pageOfEvents(events, 0, wanted{work: c.About["work"], commit: c.About["commit"], stage: c.About["stage"], run: c.About["run"]}).Events {
				got = append(got, e.N)
			}
			if !slices.Equal(got, c.Want) {
				t.Errorf("%s: %v has %v, want %v", log.Name, c.About, got, c.Want)
			}
		}
	}
}
