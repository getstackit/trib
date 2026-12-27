package cli

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/getstackit/trib/internal/engine"
)

func writeEvidenceStats(out io.Writer, s *engine.EvidenceStats, branch string, without []string) error {
	if s.Runs == 0 {
		_, err := fmt.Fprintf(out, "no complete landing runs with recorded run IDs on %s in that time\n", branch)
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "%s, %s from %s to %s, %d needed no checks\n", branch, count(s.Runs, "landing run"), s.From.Local().Format(timingLayout), s.To.Local().Format(timingLayout), s.Unchecked)
	if s.RanSeconds > 0 {
		fmt.Fprintf(w, "For current checks, evidence saved an estimated %s of %s (%s).\n", about(s.SavedSeconds), about(s.RanSeconds+s.SavedSeconds), percent(s.SavedSeconds, s.RanSeconds+s.SavedSeconds))
	}
	fmt.Fprintln(w, "\nAll checks used at landing, including retired checks")
	fmt.Fprint(w, "check\treused\tmissing\tmain\tbatch\telsewhere\tother\tworker time\tmissing time")
	if len(without) > 0 {
		fmt.Fprint(w, "\twithout")
	}
	fmt.Fprintln(w)
	checks := slices.Sorted(maps.Keys(s.Checks))
	slices.SortStableFunc(checks, func(a, b string) int { return cmp.Compare(s.Checks[b].Seconds, s.Checks[a].Seconds) })
	var missing, elsewhere, whatIf float64
	for _, name := range checks {
		c := s.Checks[name]
		total := c.Reused + c.Missing + c.Main + c.Batch + c.Elsewhere + c.Other
		fmt.Fprintf(w, "%s\t%d (%s)\t%d\t%d\t%d\t%d\t%d\t%s\t%s", name, c.Reused, percent(float64(c.Reused), float64(total)),
			c.Missing, c.Main, c.Batch, c.Elsewhere, c.Other, orDash(c.Seconds), orDash(c.MissingSeconds))
		if len(without) > 0 {
			fmt.Fprintf(w, "\t%s", orDash(c.WithoutSeconds))
		}
		fmt.Fprintln(w)
		missing += c.MissingSeconds
		elsewhere += c.ElsewhereSeconds
		whatIf += c.WithoutSeconds
	}
	fmt.Fprintln(w, "\nmissing = same inputs without evidence, main = changed inputs for one tip")
	fmt.Fprintln(w, "batch = inputs differed from every tip in a batch\nelsewhere = passed on another platform only, other = skipped earlier or unexplained")
	fmt.Fprintf(w, "Evidence on matching tips could have saved up to %s of worker time and cleared %s without checks.\n", about(missing), count(s.MissingOnly, "more run"))
	if elsewhere > 0 {
		fmt.Fprintf(w, "Checks that passed on another platform took %s of it again. Set anywhere: true on those whose answer can't depend on that.\n", about(elsewhere))
	}
	if len(without) > 0 {
		fmt.Fprintf(w, "Omitting %s could save up to %s more worker time if the checks can safely run without those files.\n", strings.Join(without, ", "), about(whatIf))
	}
	fmt.Fprintln(w, "\nagent\ttips\tchecks with evidence at submission")
	for _, name := range slices.Sorted(maps.Keys(s.Agents)) {
		a := s.Agents[name]
		fmt.Fprintf(w, "%s\t%d\t%d of %d (%s)\n", name, a.Tips, a.Proven, a.Checks, percent(float64(a.Proven), float64(a.Checks)))
	}
	if len(s.Files) > 0 {
		fmt.Fprintln(w, "\nFiles that differed from the closest tip with evidence, by number of checks")
		files := slices.Sorted(maps.Keys(s.Files))
		slices.SortStableFunc(files, func(a, b string) int { return cmp.Compare(s.Files[b], s.Files[a]) })
		for _, file := range files[:min(10, len(files))] {
			fmt.Fprintf(w, "  %d\t%q\n", s.Files[file], file)
		}
	}
	writeUnusualRuns(w, s.Checks)
	if slices.ContainsFunc(checks, func(name string) bool { return len(s.Checks[name].Shadow) > 0 }) {
		fmt.Fprintln(w, "\nShadow predictions for submitted tips, assuming the usual checks still run")
		fmt.Fprintln(w, "check\tpolicy\tsamples\tchanged\tmatches\treruns covered\textra agent time\tof which missed\tworker time at most")
		for _, name := range checks {
			for _, policy := range slices.Sorted(maps.Keys(s.Checks[name].Shadow)) {
				p := s.Checks[name].Shadow[policy]
				fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s\t%s\n", name, policy, p.Samples, p.Changed, p.Matches, p.Covered, orDash(p.AgentSeconds), orDash(p.MissedSeconds), orDash(p.WorkerSeconds))
			}
		}
		fmt.Fprintln(w, "latest uses the target alone. queue adds waiting and checking work. queue<4 skips predictions at four or more changes to that check.")
		fmt.Fprintln(w, "Matches count changed inputs only. Times are estimates from tip and landing passes.")
	}
	if slices.ContainsFunc(checks, func(name string) bool { return s.Checks[name].Trials != nil }) {
		fmt.Fprintln(w, "\nChecks run locally on predicted merges")
		fmt.Fprintln(w, "check\tattempts\tpassed\tfailed\tstopped\tmatched without rerun\tagent time\tmean landing wait")
		for _, name := range checks {
			if a := s.Checks[name].Trials; a != nil && a.Attempts > 0 {
				fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%d\t%d\t%s\t%s\n", name, a.Attempts, a.Passed, a.Attempts-a.Passed-a.Stopped, a.Stopped, a.Matched, about(a.Seconds), about(a.WaitedSeconds/float64(a.Attempts)))
			}
		}
		fmt.Fprintln(w, "Matches count once per batch. Other evidence may also have covered the same inputs.")
	}
	return w.Flush()
}

// writeUnusualRuns leaves out what happened only once, which says little.
func writeUnusualRuns(w io.Writer, checks map[string]*engine.EvidenceCounts) {
	names := slices.Sorted(maps.Keys(checks))
	names = slices.DeleteFunc(names, func(name string) bool { u := checks[name].Unusual; return u == nil || u.Runs < 2 })
	if len(names) == 0 {
		return
	}
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(checks[b].Unusual.Seconds, checks[a].Unusual.Seconds) })
	fmt.Fprintln(w, "\nChecks that ran again though the files they mostly run for hadn't changed, with today's files")
	fmt.Fprintln(w, "check\tmostly runs for\truns without\tworker time\tchanged instead, by runs")
	for _, name := range names {
		u := checks[name].Unusual
		files := slices.Sorted(maps.Keys(u.Files))
		slices.SortStableFunc(files, func(a, b string) int { return cmp.Compare(u.Files[b], u.Files[a]) })
		var changed []string
		for _, file := range files[:min(3, len(files))] {
			changed = append(changed, fmt.Sprintf("%q %d", file, u.Files[file]))
		}
		if more := len(files) - len(changed); more > 0 {
			changed = append(changed, fmt.Sprintf("%d more", more))
		}
		fmt.Fprintf(w, "%s\t%s\t%d of %d\t%s\t%s\n", name, u.Mostly, u.Runs, u.Of, orDash(u.Seconds), strings.Join(changed, ", "))
	}
	fmt.Fprintln(w, "If a check can't read those files, leave them out of its files in trib.yaml. This doesn't show whether it reads them.")
}
