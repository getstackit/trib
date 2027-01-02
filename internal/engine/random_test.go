package engine

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestTries(t *testing.T) {
	report := func(results ...string) *Tests {
		all := &Tests{}
		for _, r := range results {
			name, broken := strings.CutPrefix(r, "!")
			state := TestPassed
			if broken {
				state = TestFailed
			}
			all.Results = append(all.Results, TestResult{Name: name, State: state})
		}
		return all
	}
	for _, c := range []struct {
		about string
		runs  []*Tests // nil has no report; they all fail unless every test in them passes
		want  bool
	}{
		{"the same test each time", []*Tests{report("!a", "b"), report("!a", "b")}, false},
		{"another test each time", []*Tests{report("!a", "b"), report("a", "!b")}, true},
		{"one test each time and another once", []*Tests{report("!a", "!b"), report("!a", "b")}, false},
		{"a test that didn't get its turn again", []*Tests{report("!a", "b"), report("!b")}, false},
		{"no report", []*Tests{nil, nil}, false},
		{"no report once", []*Tests{report("!a", "b"), report("a", "!b"), nil}, false},
		{"a pass", []*Tests{nil, report("a")}, true},
		{"only passes", []*Tests{report("a"), report("a")}, false},
	} {
		var n tries
		for _, r := range c.runs {
			n.add(r != nil && len(r.failed()) == 0, r)
		}
		if got := n.random(); got != c.want {
			t.Errorf("%s: random is %t", c.about, got)
		}
	}
}

// randomly has a check on two machines that fails in the runs of the watcher that a shell
// condition names, going by how many there were. It watches until the newest commit was checked from
// nothing.
func randomly(t *testing.T, passes string, verify int) (a *fixture, c *CleanCheck, said string) {
	a, b := twoMachines(t)
	a.check("echo ran >>LOG; n=$(wc -l <LOG); " + passes)
	return verifyClean(t, a, b, verify)
}

func verifyClean(t *testing.T, a, b *fixture, verify int) (*fixture, *CleanCheck, string) {
	var c *CleanCheck
	a.git("push", "-q", "origin", "main")
	for range verify {
		b.run()
	}
	a.git("fetch", "-q", "--tags", "origin")
	if a.sharedTag() != a.git("rev-parse", "main") {
		t.Fatalf("it wasn't verified:\n%s", b.out)
	}
	b.version = strings.Repeat("b", 40)
	b.schedule.interval = time.Hour
	stop := b.watch()
	eventually(t, "it is checked from nothing", func() bool { c = a.see().Clean; return c != nil })
	stop()
	want := ""
	if c.Passed == c.Commit && len(c.Failed) == 0 {
		want = b.version
	}
	if c.VerifiedBy != want {
		t.Fatalf("expected clean verification by %q, got %+v", want, c)
	}
	return a, c, b.out.String()
}

func TestACleanCheckRepeatsBeforeItBlames(t *testing.T) {
	a, c, out := randomly(t, "test $n = 1 || test $n -gt 3", 1)
	if len(c.Failed) > 0 || len(c.Random) != 1 || a.runs() != 4 || c.Passed != c.Commit {
		t.Errorf("%d runs, %+v\n%s", a.runs(), c, out)
	}
	if !strings.Contains(out, "good fails at random: it failed 2 of 3 times in a fresh checkout") {
		t.Errorf("said\n%s", out)
	}
	if len(a.reported().Disproved) > 0 || len(a.see().Flaky) != 1 {
		t.Errorf("reported %+v", a.reported())
	}
}

// reported is what the watcher's report says, as others fetch it.
func (f *fixture) reported() Report {
	f.t.Helper()
	f.see()
	rep, err := f.repo.report("fast")
	if err != nil {
		f.t.Fatal(err)
	}
	return rep
}

// A prior check-level recovery cannot excuse an unrelated persistent failure.
func TestACleanCheckDoesNotTrustAnOldRecovery(t *testing.T) {
	a, c, out := randomly(t, "if test $n = 1; then echo transient; exit 1; fi; test $n = 2 || { echo persistent; exit 1; }", 2)
	if len(c.Failed) != 1 || c.Passed != "" || len(c.Random) != 0 || a.runs() != 6 || len(a.reported().Disproved) != 1 || !strings.Contains(c.Log, "persistent") {
		t.Fatalf("%d runs, %+v\n%s", a.runs(), c, out)
	}
}

func TestInconclusiveNeedsTheSameTestAndInputs(t *testing.T) {
	c := plannedCheck{name: "test", key: "key"}
	var book TestBook
	book.add(ran(bookStart, "key", "-a", "b"))
	book.add(ran(bookStart, "key", "a", "b"))
	var n tries
	n.add(false, ran(bookStart, "key", "-a").tests)
	if !n.inconclusive(c, book) {
		t.Fatal("blamed a known intermittent failure")
	}
	for _, other := range []plannedCheck{{name: "other", key: c.key}, {name: c.name, key: "other"}} {
		if n.inconclusive(other, book) {
			t.Fatal("matched an unrelated recovery")
		}
	}
	n.add(false, ran(bookStart, "key", "-a", "-b").tests)
	if n.inconclusive(c, book) {
		t.Fatal("a concealed b")
	}
	n.add(false, ran(bookStart, "key", "-a", "b").tests)
	if !n.inconclusive(c, book) {
		t.Fatal("didn't use current passes")
	}
	n.add(false, nil)
	if n.inconclusive(c, book) {
		t.Fatal("ignored an unreported failure")
	}
}

func TestACleanCheckStillFindsWhatFailsEachTime(t *testing.T) {
	a, c, out := randomly(t, "test $n = 1", 1)
	if len(c.Failed) != 1 || len(c.Random) > 0 || a.runs() != 5 || len(a.reported().Disproved) != 1 {
		t.Errorf("%d runs, %+v\n%s", a.runs(), c, out)
	}
}

func TestACleanCheckWithAlternatingFailuresNeedsAFreshPass(t *testing.T) {
	a, b := twoMachines(t)
	cmd := `n=$(wc -l <LOG)
      test "$n" != 1 || exit 0
      if test "$n" = 2; then bad=a; good=b; else bad=b; good=a; fi
      echo "<testsuite><testcase name='$bad'><failure/></testcase><testcase name='$good'/></testsuite>" >junit.xml
      exit 1`
	a.write("trib.yaml", strings.ReplaceAll(strings.Replace(reports, "! ls fail-* 2>/dev/null", cmd, 1), "LOG", a.log))
	a.git("commit", "-q", "-m", "alternating failures")
	_, c, out := verifyClean(t, a, b, 1)
	if c.Passed != "" || len(c.Failed) != 1 || len(c.Broke) != 1 || !strings.Contains(c.Broke[0], "inconclusive") || len(a.reported().Disproved) != 1 {
		t.Fatalf("%+v\n%s", c, out)
	}
}

// A slow machine can fail good work each time, so trib asks only that check again later.
func TestACleanCheckWithoutAnAnswerIsTriedAgain(t *testing.T) {
	for name, cmd := range map[string]string{
		"other tests fail each time": `n=$(wc -l <LOG)
      test "$n" = 1 || test "$n" -gt 5 && exit 0
      if test "$n" = 2; then bad=a; good=b; else bad=b; good=a; fi
      echo "<testsuite><testcase name='$bad'><failure/></testcase><testcase name='$good'/></testsuite>" >junit.xml
      exit 1`,
		"it says so":                 `n=$(wc -l <LOG); test "$n" = 2 && exit 75; exit 0`,
		"it says so after a failure": `n=$(wc -l <LOG); test "$n" = 2 && exit 1; test "$n" = 3 && exit 75; exit 0`,
	} {
		t.Run(name, func(t *testing.T) {
			a, b := twoMachines(t)
			other := a.log + ".other"
			config := strings.ReplaceAll(strings.Replace(reports, "! ls fail-* 2>/dev/null", cmd, 1), "LOG", a.log)
			config = strings.Replace(config, "stages:", "  other: echo ran >> "+other+"\nstages:", 1)
			a.write("trib.yaml", strings.Replace(config, "[good]", "[good, other]", 1))
			a.git("commit", "-q", "-m", "no answer")
			_, c, out := verifyClean(t, a, b, 1)
			if c.Passed != "" || len(c.Unsure) != 1 || c.RanBy != b.version {
				t.Fatalf("%+v\n%s", c, out)
			}
			if disproved := len(a.reported().Disproved); disproved != len(c.Failed) {
				t.Fatalf("%d disproved, %+v", disproved, c)
			}
			b.schedule.interval, b.schedule.lastAttempt = time.Millisecond, time.Time{}
			stop := b.watch()
			eventually(t, "it has an answer", func() bool { c = a.see().Clean; return c.Passed == c.Commit })
			stop()
			if len(c.Failed)+len(c.Unsure)+len(c.Broke) > 0 || c.VerifiedBy != b.version || len(a.reported().Disproved) > 0 {
				t.Errorf("%+v, disproved %+v\n%s", c, a.reported().Disproved, b.out)
			}
			ran, err := os.ReadFile(other)
			if err != nil || strings.Count(string(ran), "ran") != 2 {
				t.Errorf("the check with an answer ran again: %q, %v", ran, err)
			}
		})
	}
}

func TestACleanCheckSaysThatNoCommitBrokeIt(t *testing.T) {
	a, b := twoMachines(t)
	outage := a.log + ".outage"
	a.check("test ! -e " + outage)
	a.git("push", "-q", "origin", "main")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	b.schedule.interval = time.Millisecond
	stop := b.watch()
	first := a.git("rev-parse", "main")
	eventually(t, "it passes in a fresh checkout", func() bool { c := a.see().Clean; return c != nil && c.Passed == first })
	stop()
	a.push("one")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outage, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	stop = b.watch()
	var c *CleanCheck
	eventually(t, "it fails there", func() bool { c = a.see().Clean; return len(c.Failed) == 1 })
	stop()
	if len(c.Changed) != 1 || len(c.Culprits) > 0 || len(c.Broke) != 1 || !strings.Contains(c.Broke[0], "now fails on "+short(first)+" too") {
		t.Errorf("found %+v", c)
	}
}
