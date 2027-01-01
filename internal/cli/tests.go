package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/getstackit/trib/internal/engine"
)

var testsCmd = command{
	name: "tests", run: testsCommand, shared: localHelp,
	help: `  trib tests [-ref main]                 show which tests fail at random, got slower or
                                         never run, for checks that say in trib.yaml where
                                         their test reports are
      -retries                           show retry costs, recoveries and related failures
      -json                              show it for programs
      mute NAME -why "reason"            have the failures of a test that fails at random
                                         not count for 7 days; it still runs
      unmute NAME                        have them count again
      -by "Ann"                          who asked for mute or unmute
      -check name                        mute or unmute it only in this check
`,
}

func testsCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	if len(args) > 0 && (args[0] == "mute" || args[0] == "unmute") {
		return muteCommand(ctx, flags, args[0], args[1:])
	}
	var asJSON, retries bool
	flags.BoolVar(&retries, "retries", false, "")
	repo := repositoryFlags(flags)
	flags.BoolVar(&asJSON, "json", false, "")
	if err := parse(flags, args); err != nil {
		return err
	}
	t, err := repo.reader()
	if err != nil {
		return err
	}
	if retries {
		report, err := t.Retries(ctx, repo.ref)
		if err != nil {
			return err
		}
		if asJSON {
			return writeJSON(os.Stdout, report)
		}
		return writeRetries(os.Stdout, report)
	}
	s, err := t.FreshTests(ctx, repo.ref)
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(os.Stdout, s)
	}
	return writeTests(os.Stdout, s, repo.ref, time.Now())
}

// muteCommand is both trib tests mute and trib tests unmute. The name comes first, as it may
// have anything in it.
func muteCommand(ctx context.Context, flags *flag.FlagSet, what string, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("say which test first, as in trib tests %s TestName; trib tests lists them", what)
	}
	opts := engine.MuteOptions{Test: args[0]}
	repo := targetFlags(flags)
	flags.StringVar(&opts.Check, "check", "", "")
	flags.StringVar(&opts.By, "by", "", "")
	flags.StringVar(&opts.Why, "why", "", "")
	if err := parse(flags, args[1:]); err != nil {
		return err
	}
	t, err := repo.open()
	if err != nil {
		return err
	}
	if what == "unmute" {
		return t.Unmute(ctx, repo.ref, opts)
	}
	return t.Mute(ctx, repo.ref, opts)
}

func writeTests(wr io.Writer, s engine.TestSummary, ref string, now time.Time) error {
	out := bufio.NewWriter(wr)
	if s.Updated == nil {
		fmt.Fprintf(out, "nothing is known about the tests on %s: no check that trib watch ran there says how they went\nadd tests to a check in trib.yaml, with the path of the JUnit report that it writes\n", ref)
		return out.Flush()
	}
	fmt.Fprintf(out, "%s in %s, last seen %s ago\n", plural(s.Known, "test"), plural(len(s.Checks), "check"), seconds(now.Sub(*s.Updated).Seconds()))
	fmt.Fprintf(out, "in 14 days %d of %s failed on files that also passed", s.Flaky, plural(s.Runs, "run"))
	if s.Wasted > 0 {
		fmt.Fprintf(out, ", which took %s", seconds(s.Wasted))
	}
	fmt.Fprintln(out)
	part := func(title string, tests []engine.TestNews, say func(engine.TestNews) string) {
		if len(tests) == 0 {
			return
		}
		fmt.Fprintf(out, "\n%s\n", title)
		// Aligned first, as what a test printed would end the columns.
		var lines strings.Builder
		w := tabwriter.NewWriter(&lines, 0, 0, 2, ' ', 0)
		for _, t := range tests {
			fmt.Fprintf(w, "  %s\t%s\t%s\n", t.Name, t.Check, say(t))
		}
		w.Flush()
		i := 0
		for line := range strings.Lines(lines.String()) {
			out.WriteString(line)
			if last := tests[i].Last; last != nil {
				for _, said := range failureLines(last.Said) {
					fmt.Fprintf(out, "      %s\n", said)
				}
			}
			i++
		}
	}
	part("muted, so their failures don't count", s.Muted, func(t engine.TestNews) string {
		said := fmt.Sprintf("until %s, by %s: %s", t.Mute.Until.Local().Format("Mon 2 Jan 15:04"), t.Mute.By, t.Mute.Why)
		if t.Mute.Until.Sub(now) <= 24*time.Hour {
			said += ", expires within a day"
		}
		if t.Streak > 0 {
			prefix := ""
			if t.AtLeast {
				prefix = "at least "
			}
			said += fmt.Sprintf(", passed %s%s in a row", prefix, plural(t.Streak, "time"))
		}
		if t.Let > 0 {
			said += fmt.Sprintf("; %s let through", plural(t.Let, "failure"))
		}
		return said
	})
	part("fail at random, those that waste the most first", s.Random, func(t engine.TestNews) string {
		said := fmt.Sprintf("%d of %s, which took %s, last %s ago", t.Flaky, plural(t.Runs, "run"), seconds(t.Wasted), seconds(now.Sub(t.Last.Time).Seconds()))
		if t.Last.On != "" {
			said += " on " + t.Last.On
		}
		if t.Last.Branch != "" {
			said += " for " + t.Last.Branch
		}
		if more := t.Failed - t.Flaky; more > 0 {
			said += fmt.Sprintf("; %d more failed for good", more)
		}
		return said
	})
	part("previous failures in tests no longer reported", s.Inactive, func(t engine.TestNews) string {
		label := fmt.Sprintf("%s, %d intermittent, last %s ago", plural(t.Failed, "failure"), t.Flaky, seconds(now.Sub(t.Last.Time).Seconds()))
		if t.Group != "" {
			label += " in " + t.Group
		}
		return label
	})
	part("got slower", s.Slower, func(t engine.TestNews) string {
		return fmt.Sprintf("%s lately, %s before", seconds(t.Lately), seconds(t.Usually))
	})
	part("never run", s.Skipped, func(t engine.TestNews) string {
		if t.Why == "" {
			return "skipped"
		}
		return "skipped: " + t.Why
	})
	return out.Flush()
}

// mostFailureLines is how many lines trib tests shows of what a failed test printed.
const mostFailureLines = 12

// failureLines is what a failed test printed, without empty lines and those with which go test
// says that a test starts, waits or ends. Of a lot it leaves out the middle, since some tools say
// first what went wrong and others last.
func failureLines(said string) []string {
	var lines []string
	for line := range strings.Lines(ansi.Strip(said)) {
		line = strings.TrimRightFunc(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\t' {
				return -1
			}
			return r
		}, line), unicode.IsSpace)
		start := strings.TrimSpace(line)
		if start == "" || start == "Failed" || strings.HasPrefix(start, "=== ") || strings.HasPrefix(start, "--- FAIL: ") {
			continue
		}
		lines = append(lines, strings.ReplaceAll(line, "\t", "    "))
	}
	indent := -1
	for _, line := range lines {
		if n := len(line) - len(strings.TrimLeft(line, " ")); indent < 0 || n < indent {
			indent = n
		}
	}
	for i := range lines {
		lines[i] = lines[i][indent:]
	}
	if cut := len(lines) - mostFailureLines; cut > 0 {
		half := mostFailureLines / 2
		lines = slices.Replace(lines, half, half+cut, fmt.Sprintf("[%s left out, see trib tests -json]", plural(cut, "line")))
	}
	return lines
}

func writeRetries(w io.Writer, r engine.RetryReport) error {
	out := bufio.NewWriter(w)
	fmt.Fprintf(out, "Retained retries since %s\n", r.Since.Local().Format(time.DateOnly))
	rates := func(name string, all []engine.RetryRate) {
		if len(all) == 0 {
			fmt.Fprintf(out, "%s: no recorded retries\n", name)
			return
		}
		for _, a := range all {
			fmt.Fprintf(out, "%s attempt %d: %d of %d recovered (%.1f%%), %s extra\n", name, a.Attempt, a.Recovered, a.Tried, 100*float64(a.Recovered)/float64(a.Tried), seconds(a.Seconds))
		}
	}
	rates("Local commit", r.Commit)
	if r.BaseSeconds > 0 {
		fmt.Fprintf(out, "Comparisons without the change took %s\n", seconds(r.BaseSeconds))
	}
	rates("Landing", r.Landing)
	for _, n := range slices.Sorted(maps.Keys(r.Recovered)) {
		fmt.Fprintf(out, "Commit evidence: %s recovered after %s\n", plural(r.Recovered[n], "check"), plural(n, "failure"))
	}
	fmt.Fprintf(out, "%d of %d tips returned by checks later landed unchanged (possible false handbacks)\n", len(r.Unchanged), r.Returned)
	for _, tip := range r.Unchanged {
		fmt.Fprintf(out, "  %s\n", short(tip))
	}
	groups := func(title string, all []engine.FailureGroup) {
		fmt.Fprintf(out, "\n%s (%d)\n", title, len(all))
		for _, g := range all[:min(len(all), 10)] {
			fmt.Fprintf(out, "  %s  %s  %s  %s\n", g.Time.Local().Format("Jan 02 15:04"), short(g.Commit), g.Source, strings.Join(g.Checks, ", "))
			if g.Hint != "" {
				fmt.Fprintf(out, "    %s\n", g.Hint)
			}
		}
	}
	groups("Checks that failed together", r.Groups)
	groups("Failures on landed commits", r.After)
	if len(r.Local) > 0 {
		fmt.Fprintln(out, "\nRecent local failures (full retained attempts in -retries -json)")
	}
	for _, h := range slices.Backward(r.Local[max(0, len(r.Local)-5):]) {
		fmt.Fprintf(out, "  %s  %s  %s on %s\n", h.Time.Local().Format("Jan 02 15:04"), short(h.Candidate), h.Check, h.On)
		for _, a := range h.Attempts {
			where, state := "staged", "failed"
			if a.Base {
				where = "base"
			}
			if a.Passed {
				state = "passed"
			} else if a.Timeout {
				state = "timed out"
			}
			fmt.Fprintf(out, "    %s %s in %s %s\n", where, state, seconds(a.Seconds), strings.Join(a.Tests, ", "))
			for _, line := range failureLines(a.Output) {
				fmt.Fprintf(out, "      %s\n", line)
			}
		}
	}
	return out.Flush()
}
