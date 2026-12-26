package engine

import (
	"errors"
	"strings"
	"testing"
)

const twoChecks = `checks:
  page: echo page >> LOG; ! test -e broken
  slow: echo slow >> LOG
stages:
  - name: fast
    checks: [page, slow]
`

func (f *fixture) try(checks ...string) (string, error) {
	f.t.Helper()
	f.out.Reset()
	err := newTrib(f.repo, f.backend, f.out).Check(f.t.Context(), CommitOptions{Target: "main", Only: checks})
	return f.out.String(), err
}

func TestCommitDoesNotRepeatWhatCheckRan(t *testing.T) {
	f := newFixture(t)
	f.withParts(twoChecks)
	f.ran()
	f.write("new", "")
	head := f.git("rev-parse", "HEAD")
	if out, err := f.try("page"); err != nil || f.ran() != "page" || f.git("rev-parse", "HEAD") != head {
		t.Fatalf("err = %v, said\n%s", err, out)
	}
	if err := f.commitFor("main"); err != nil {
		t.Fatalf("%v\n%s", err, f.out)
	}
	if ran := f.ran(); ran != "slow" {
		t.Errorf("trib commit ran %q", ran)
	}
	for _, passed := range []string{"page passed", "slow passed"} {
		if said := f.git("log", "-1", "--format=%B"); !strings.Contains(said, passed) {
			t.Errorf("no %q in\n%s", passed, said)
		}
	}
	if out, err := f.try(); err != nil || f.ran() != "" { // with nothing staged
		t.Errorf("err = %v, said\n%s", err, out)
	}
}

func TestCheckStopsAtTheFirstTryThatFails(t *testing.T) {
	f := newFixture(t)
	f.withParts(twoChecks)
	f.ran()
	f.write("broken", "")
	out, err := f.try("page")
	if !errors.Is(err, ErrChecksFailed) || !strings.Contains(out, "page failed, so") || f.ran() != "page" {
		t.Fatalf("err = %v, said\n%s", err, out)
	}
	f.git("rm", "-qf", "broken")
	if out, err := f.try("page"); err != nil {
		t.Fatalf("err = %v, said\n%s", err, out)
	}
}

func TestCheckNamesTheChecksThereAre(t *testing.T) {
	f := newFixture(t)
	f.withParts(twoChecks)
	if _, err := f.try("pages"); err == nil || !strings.Contains(err.Error(), "only page, slow") {
		t.Fatal(err)
	}
}
