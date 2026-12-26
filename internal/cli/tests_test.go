package cli

import (
	"flag"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

func TestWriteTests(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	seen := now.Add(-4 * time.Minute)
	s := engine.TestSummary{Updated: &seen, Known: 774, Runs: 412, Flaky: 7, Wasted: 1385, Checks: make([]engine.CheckTotals, 5),
		Muted: []engine.TestNews{{Name: "TestUpload", Check: "test", Let: 2, Mute: &engine.Mute{By: "Ann", Why: "waits for a clock", Until: time.Date(2027, 1, 2, 9, 30, 0, 0, time.Local)}}},
		Random: []engine.TestNews{{Name: "TestCheckout", Check: "test", Runs: 412, Failed: 5, Flaky: 4, Wasted: 860, Last: &engine.TestFailure{Time: now.Add(-95 * time.Minute), On: "linux/amd64", Branch: "cart/total",
			Said: "Failed\n=== RUN   TestCheckout\n    cart_test.go:41: timed out\n        \n        \x1b[31mtotal\x1b[0m is 0\n--- FAIL: TestCheckout (3.27s)"}},
			{Name: "TestPay", Check: "test-2", Runs: 9, Flaky: 1, Wasted: 50, Last: &engine.TestFailure{Time: now.Add(-time.Minute)}}},
		Slower:  []engine.TestNews{{Name: "TestSearch", Check: "test", Lately: 9.1, Usually: 3.2}},
		Skipped: []engine.TestNews{{Name: "TestPrinter", Check: "test", Why: "needs a printer"}}}
	const want = `774 tests in 5 checks, last seen 4m0s ago
in 14 days 7 of 412 runs failed on files that also passed, which took 23m5s

muted, so their failures don't count
  TestUpload  test  until Sat 2 Jan 09:30, by Ann: waits for a clock; 2 failures let through

fail at random, those that waste the most first
  TestCheckout  test    4 of 412 runs, which took 14m20s, last 1h35m0s ago on linux/amd64 for cart/total; 1 more failed for good
      cart_test.go:41: timed out
          total is 0
  TestPay       test-2  1 of 9 runs, which took 50s, last 1m0s ago

got slower
  TestSearch  test  9.1s lately, 3.2s before

never run
  TestPrinter  test  skipped: needs a printer
`
	var out strings.Builder
	if err := writeTests(&out, s, "main", now); err != nil || out.String() != want {
		t.Errorf("%v, wrote\n%s", err, out.String())
	}
	out.Reset()
	if err := writeTests(&out, engine.TestSummary{}, "main", now); err != nil || !strings.Contains(out.String(), "add tests to a check") {
		t.Errorf("%v, wrote\n%s", err, out.String())
	}
}

func TestFailureLinesKeepBothEnds(t *testing.T) {
	var said strings.Builder
	for i := range 20 {
		fmt.Fprintf(&said, "line %d\n", i+1)
	}
	got := failureLines(said.String())
	if len(got) != 13 || got[0] != "line 1" || got[5] != "line 6" || got[6] != "[8 lines left out, see trib tests -json]" || got[7] != "line 15" || got[12] != "line 20" {
		t.Errorf("got %q", got)
	}
	if got := failureLines("Failed\n\n"); len(got) != 0 {
		t.Errorf("got %q from nothing", got)
	}
}

func TestMutingNeedsTheTestFirst(t *testing.T) {
	flags := flag.NewFlagSet("tests", flag.ContinueOnError)
	if err := testsCommand(t.Context(), flags, []string{"mute", "-why", "x"}); err == nil || !strings.Contains(err.Error(), "which test first") {
		t.Error(err)
	}
}

func TestWriteRetries(t *testing.T) {
	var out strings.Builder
	r := engine.RetryReport{Commit: []engine.RetryRate{{Attempt: 2, Tried: 4, Recovered: 3, Seconds: 12}}, Local: []engine.LocalRetries{{Check: "test", Attempts: []engine.LocalAttempt{{Output: "\x1b[31mfailed\x1b[0m"}}}}}
	if err := writeRetries(&out, r); err != nil || !strings.Contains(out.String(), "3 of 4 recovered (75.0%), 12s extra") || strings.Contains(out.String(), "\x1b") {
		t.Fatal(out.String(), err)
	}
}

func TestTestsShowExpiringMuteAndPreviousFailure(t *testing.T) {
	now := time.Now()
	s := engine.TestSummary{Updated: &now, Muted: []engine.TestNews{{Name: "waiting", Check: "test", Mute: &engine.Mute{Until: now.Add(time.Hour)}, Streak: 60, AtLeast: true}}, Inactive: []engine.TestNews{{Name: "retired", Group: "old/package", Check: "test", Failed: 1, Last: &engine.TestFailure{Time: now, Said: "no lock"}}}}
	var out strings.Builder
	if err := writeTests(&out, s, "main", now); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"expires within a day", "passed at least 60 times in a row", "old/package", "no lock"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
}
