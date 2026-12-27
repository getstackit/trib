package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

type eventFilter struct {
	work, stage, run, landing, kind, reason, by string
	failed                                      bool
	from                                        time.Time
}

func (f eventFilter) matches(e engine.Event) bool {
	return (f.work == "" || e.Branch == f.work || slices.Contains(e.Branches, f.work)) &&
		(f.landing == "" || e.Landing == f.landing || slices.Contains(e.Landings, f.landing)) &&
		(f.run == "" || e.Run == f.run) && (f.stage == "" || e.Stage == f.stage) &&
		(f.by == "" || e.By == f.by || e.Actor == f.by) &&
		(f.kind == "" || string(e.Kind) == f.kind) && (f.reason == "" || string(e.Reason) == f.reason) &&
		(!f.failed || e.Failed()) && !e.Time.Before(f.from)
}

// Only the initial history is limited by -n. Print subsequent batches in full.
func (f eventFilter) printer(out io.Writer, branch string, n int, asJSON, follow bool) func([]engine.Event) error {
	first := true
	encoder := json.NewEncoder(out)
	return func(events []engine.Event) error {
		if f != (eventFilter{}) {
			var matching []engine.Event
			for _, e := range events {
				if f.matches(e) {
					matching = append(matching, e)
				}
			}
			if first && len(matching) == 0 && !follow && !asJSON {
				_, err := fmt.Fprintf(out, "no matching events for %s\n", branch)
				return err
			}
			events = matching
		}
		if first {
			first = false
			if len(events) == 0 && !follow && !asJSON {
				_, err := fmt.Fprintf(out, "nothing has been written down about %s yet; trib watch does that\n", branch)
				return err
			}
			events = events[max(0, len(events)-n):]
		}
		for _, e := range events {
			if asJSON {
				if err := encoder.Encode(e); err != nil {
					return err
				}
			} else if _, err := fmt.Fprintf(out, "%s  %s\n", e.Time.Local().Format("2006-01-02 15:04:05"), e); err != nil {
				return err
			}
		}
		return nil
	}
}
