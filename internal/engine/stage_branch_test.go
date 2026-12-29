package engine

import (
	"strings"
	"testing"
)

// Stage names, and therefore confidence tags, can coincide across branches.
// Exercise both a divergent tip and one reachable through the second parent.
func TestStagesStayOnTheWatchedBranch(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", "checks:\n  quick: echo quick\n  slow: echo slow\nstages:\n  - name: fast\n    checks: [quick]\n  - name: soak\n    checks: [slow]\n")
	a.recordStaged("shared stages")
	a, b := shareFixture(t, a)
	a.git("switch", "-q", "-c", "release/v1")
	a.write("release-only", "")
	a.recordStaged("release only")
	release := a.git("rev-parse", "HEAD")
	a.git("push", "-q", "origin", "release/v1")
	if err := a.Run(t.Context(), "release/v1", "fast"); err != nil {
		t.Fatal(err)
	}
	if got := a.shared("confidence/fast"); got != release {
		t.Fatalf("release branch passed %s", got)
	}
	check := func() {
		t.Helper()
		for _, stage := range []string{"soak", "fast"} {
			s := b.stage(stage)
			if s.State != StageStateWaiting || s.Target != "" || !strings.Contains(s.Waiting, "confidence/fast") {
				t.Errorf("main %s got state %s, target %s, waiting %q", stage, s.State, s.Target, s.Waiting)
			}
			b.earlyRun(stage)
		}
		if got := a.shared("confidence/soak"); got != "" {
			t.Errorf("main checked %s", got)
		}
		if got := a.shared("confidence/fast"); got != release {
			t.Errorf("main took over the release tag at %s", got)
		}
	}
	check()
	a.git("switch", "-q", "main")
	a.git("merge", "--no-ff", "-qm", "merge release", "release/v1")
	a.git("push", "-q", "origin", "main")
	check()
	if err := a.Run(t.Context(), "release/v1", "soak"); err != nil {
		t.Fatal(err)
	}
	if got := a.shared("confidence/soak"); got != release {
		t.Fatalf("release soak passed %s", got)
	}
}

func TestStageTagRaceAcrossBranches(t *testing.T) {
	t.Run("local", func(t *testing.T) { testStageTagRace(t, twoMachines) })
	t.Run("git", func(t *testing.T) { testStageTagRace(t, gitTransferMachines) })
}

func testStageTagRace(t *testing.T, machines func(*testing.T) (*fixture, *fixture)) {
	a, b := machines(t)
	a.work("release", "other", "")
	release := a.git("rev-parse", "release")
	b.backend = raceBackend{b.backend, func() {
		a.git("push", "-q", "origin", "release:refs/tags/confidence/fast")
	}}
	if err := b.run(); err == nil || !strings.Contains(err.Error(), "confidence/fast") {
		t.Errorf("expected a tag conflict, got %v", err)
	}
	if got := a.git("ls-remote", "origin", "refs/tags/confidence/fast"); !strings.HasPrefix(got, release+"\t") {
		t.Fatalf("overwrote %s with %s", release, got)
	}
}

// A release-only change to ignored files must not make main's environment
// appear to have passed the release commit, even when it runs the common base.
func TestEnvironmentStaysOnTheWatchedBranch(t *testing.T) {
	a, b, staging, _ := withEnvironments(t)
	a.write("trib.yaml", "ignore: [notes]\n"+a.git("show", "HEAD:trib.yaml")+"\n")
	a.recordStaged("ignore notes")
	a.git("push", "-q", "origin", "main")
	main := a.git("rev-parse", "main")
	staging.running.Store(main)
	a.work("release", "notes", "change")
	other := a.git("rev-parse", "release")
	a.git("push", "-q", "origin", "release:refs/tags/confidence/fast")
	b.earlyRun("staging")
	if got := a.shared("confidence/staging"); got != "" {
		t.Fatalf("staging passed %s", got)
	}
	a.git("push", "-q", "origin", "+release:refs/tags/env/staging")
	if s := b.stage("staging"); s.Target != "" || s.State != StageStateWaiting {
		t.Errorf("staging chose %s for %s with %s running", s.Target, main, other)
	}
}
