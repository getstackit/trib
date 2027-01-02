package engine

import (
	"cmp"
	"slices"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

// CheckRun is one run of a check on the files that it failed on. Several that are far slower than
// usual and fail on other tests each time say more about the machine than about the work.
type CheckRun struct {
	Time    time.Time `json:"time"` // when it ended
	Seconds float64   `json:"seconds,omitempty"`
	Passed  bool      `json:"passed"`
	Tests   []string  `json:"tests,omitempty"` // those that failed
}

// addRuns tells how each broken check did on the same files, as far as the reports of its tests say.
func (t *Trib) addRuns(s *Snapshot, breaks []Break) {
	if !slices.ContainsFunc(breaks, func(b Break) bool { return len(b.Checks) > 0 }) {
		return
	}
	var book TestBook
	if t.repo.readReport(protocol.TestsOf(s.Branch), &book) != nil {
		return // it only adds to what is known
	}
	for _, b := range breaks {
		var disproved []Disproof
		if b.Kind == "leftovers" {
			if rep, err := t.repo.report(b.Stage); err == nil {
				disproved = rep.Disproved
			}
		}
		for i := range b.Checks {
			c := &b.Checks[i]
			for _, known := range book.Checks {
				if known.Name == c.Name {
					c.Runs, c.Usual = known.runsOn(known.failedOn(b.Commit, disproved))
				}
			}
		}
	}
}

// failedOn finds which files a commit failed with. Evidence can come from other work that had
// the same files, and then the disproof knows them.
func (c CheckTests) failedOn(commit string, disproved []Disproof) EvidenceKey {
	for _, d := range disproved {
		if d.Check == c.Name && d.Commit == commit {
			return d.Key
		}
	}
	var last TestFailure
	for _, t := range c.Tests {
		for _, f := range t.Failures {
			if f.Commit == commit && f.Time.After(last.Time) {
				last = f
			}
		}
	}
	return last.Key
}

// runsOn returns the runs on some files, oldest first, and how many seconds the check usually
// takes when it passes.
func (c CheckTests) runsOn(key EvidenceKey) ([]CheckRun, float64) {
	if key == "" {
		return nil, 0
	}
	type id struct {
		key EvidenceKey
		at  int64
	}
	all := map[id]*CheckRun{}
	run := func(key EvidenceKey, at time.Time, seconds float64) *CheckRun {
		i := id{key, at.UnixNano()}
		if all[i] == nil {
			all[i] = &CheckRun{Time: at, Passed: true}
		}
		all[i].Seconds = cmp.Or(all[i].Seconds, seconds)
		return all[i]
	}
	for _, t := range c.Tests {
		for _, f := range t.Failures {
			r := run(f.Key, f.Time, f.Seconds)
			r.Passed = r.Passed && f.Let
			r.Tests = append(r.Tests, t.Name)
		}
		for _, r := range t.Runs {
			at := run(r.Key, r.Time, r.CheckSeconds)
			at.Passed = at.Passed && (!r.Failed || slices.Contains(at.Tests, t.Name))
		}
	}
	var here []CheckRun
	var usual []float64
	for i, r := range all {
		if i.key == key {
			slices.Sort(r.Tests)
			r.Tests = slices.Compact(r.Tests)
			here = append(here, *r)
		}
		if r.Passed && r.Seconds > 0 {
			usual = append(usual, r.Seconds)
		}
	}
	slices.SortFunc(here, func(a, b CheckRun) int { return a.Time.Compare(b.Time) })
	return here, middle(usual)
}
