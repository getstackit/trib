package cli

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

const timingLayout = "2006-01-02 15:04"

func seconds(s float64) string { return engine.DurationText(time.Duration(s * float64(time.Second))) }

func writeTimesJSON(w io.Writer, s *engine.Snapshot) error {
	type stage struct {
		Name    string          `json:"name"`
		Timings []engine.Timing `json:"timings,omitempty"`
		Flaky   []engine.Flake  `json:"flaky,omitempty"`
		Outages []engine.Outage `json:"outages,omitempty"`
	}
	report := struct {
		Stages []stage          `json:"stages"`
		Landed []engine.Landing `json:"landed"`
	}{Stages: make([]stage, 0, len(s.Stages)), Landed: []engine.Landing{}}
	for _, st := range s.Stages {
		report.Stages = append(report.Stages, stage{st.Name, st.Timings, st.Flaky, st.Outages})
	}
	if s.Queue != nil && len(s.Queue.Landed) > 0 {
		report.Landed = s.Queue.Landed
	}
	return writeJSON(w, report)
}

func writeTimes(wr io.Writer, s *engine.Snapshot) error {
	out := bufio.NewWriter(wr)
	for _, write := range []func(io.Writer, engine.StageSnapshot) error{writeCheckTimes, writeFlaky, writeOutages} {
		for _, st := range s.Stages {
			if err := write(out, st); err != nil {
				return err
			}
		}
	}
	if s.Queue == nil || len(s.Queue.Landed) == 0 {
		return out.Flush()
	}
	fmt.Fprintln(out, "landing")
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "  commit\tlanded\twaited\ttogether\tbranch")
	for _, l := range s.Queue.Landed {
		fmt.Fprintf(w, "  %s\t%s\t%s\t%d\t%s\n", short(l.Commit), l.Time.Local().Format(timingLayout), seconds(l.Waited), l.Together, l.Branch)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return out.Flush()
}

func writeCheckTimes(out io.Writer, st engine.StageSnapshot) error {
	fmt.Fprintln(out, st.Name)
	if len(st.Timings) == 0 {
		fmt.Fprintln(out, "  no checks have been timed yet")
		return nil
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprint(w, "  commit\tfinished\tby")
	for _, c := range st.Checks {
		fmt.Fprintf(w, "\t%s", c.Name)
	}
	fmt.Fprintln(w)
	for _, timing := range st.Timings {
		fmt.Fprintf(w, "  %s\t%s\t%s", short(timing.Commit), timing.Time.Local().Format(timingLayout), timing.By)
		for _, c := range st.Checks {
			fmt.Fprintf(w, "\t%s", timingCell(timing, c.Name))
		}
		fmt.Fprintln(w)
	}
	writeMemory(w, st)
	return w.Flush()
}

// writeMemory ends the table of times with the most memory that any of those runs needed.
func writeMemory(w io.Writer, st engine.StageSnapshot) {
	most := map[string]engine.Memory{}
	for _, timing := range st.Timings {
		for _, c := range timing.Checks {
			if c.Memory > 0 {
				most[c.Name] = max(most[c.Name], c.Memory)
			}
		}
	}
	if len(most) == 0 {
		return
	}
	fmt.Fprint(w, "  peak app memory\t\t")
	for _, c := range st.Checks {
		if m, ok := most[c.Name]; ok {
			fmt.Fprintf(w, "\t%s", m)
		} else {
			fmt.Fprint(w, "\t-")
		}
	}
	fmt.Fprintln(w)
}

func writeOutages(out io.Writer, st engine.StageSnapshot) error {
	if len(st.Outages) == 0 {
		return nil
	}
	fmt.Fprintf(out, "%s was broken\n", st.Name)
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "  commit\tnoticed\tlasted\tchecks\tend\twhy")
	for _, o := range st.Outages {
		fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n", short(o.Commit), o.Began.Local().Format(timingLayout),
			o.DurationText(), strings.Join(o.Checks, ", "), o.Resolution(), cmp.Or(o.Why, "-"))
	}
	return w.Flush()
}

func timingCell(t engine.Timing, check string) string {
	for _, c := range t.Checks {
		if c.Name == check {
			took := seconds(c.Seconds)
			if c.State == engine.CheckStateFailed {
				took += " failed"
			}
			return took
		}
	}
	return "-"
}

// writeFlaky lists which checks of a stage failed and then passed, the worst first.
func writeFlaky(out io.Writer, s engine.StageSnapshot) error {
	if len(s.Flaky) == 0 {
		return nil
	}
	by := map[string][]engine.Flake{}
	var names []string
	for _, f := range s.Flaky {
		if by[f.Check] == nil {
			names = append(names, f.Check)
		}
		by[f.Check] = append(by[f.Check], f)
	}
	slices.SortStableFunc(names, func(a, b string) int { return len(by[b]) - len(by[a]) })
	fmt.Fprintf(out, "%s, checks that failed and then passed on the same files\n", s.Name)
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "  check\ttimes\tlast\twhere")
	for _, name := range names {
		last := by[name][0]
		fmt.Fprintf(w, "  %s\t%d\t%s\t%s\n", name, len(by[name]), last.Time.Local().Format(timingLayout), strings.TrimPrefix(last.Where(), "on "))
	}
	return w.Flush()
}
