package engine

import (
	"fmt"
	"slices"
	"time"
)

// Disproof is evidence that turned out to be wrong: the check passed, and then failed from
// nothing on the same commit.
type Disproof struct {
	Check  string      `json:"check"`
	Key    EvidenceKey `json:"key"`
	Commit string      `json:"commit"`
	Time   time.Time   `json:"time"`
}

// Flake is a check that failed and then passed with the same evidence key, so on the same
// files.
type Flake struct {
	Check string      `json:"check"`
	Key   EvidenceKey `json:"key"`
	// Commit is what it was about. For work that was landing, that is the work and not the
	// merge that was checked, which nobody else has seen.
	Commit string    `json:"commit"`
	Branch string    `json:"branch,omitempty"` // the work, if it was landing
	By     string    `json:"by"`               // commit, land, run or clean, as in a Timing
	Time   time.Time `json:"time"`             // when it passed
	Failed int       `json:"failed"`           // how often it failed before that
	Output string    `json:"output,omitempty"` // the end of what it printed the last time it failed
	Tests  []string  `json:"tests,omitempty"`  // which of its tests failed then, if its report said so
}

const (
	// keepFlakes is how many flakes a report carries and a snapshot shows, and flakeOutputs
	// how many of them have what the check printed.
	keepFlakes   = 50
	flakeOutputs = 3
)

// flake describes a check that passed on a commit after it had failed.
func (t *Trib) flake(c plannedCheck, commit string, before failures) Flake {
	f := Flake{Check: c.name, Key: c.key, Commit: commit, By: "run", Time: time.Now(), Failed: before.count, Output: before.output, Tests: before.tests}
	if past, err := t.repo.past(commit); err == nil && len(past) > 0 {
		f.landing(past[0].message)
	}
	return f
}

// landing fills in which work a flake is about, if the message is that of its merge.
func (f *Flake) landing(message string) {
	if values := said(message, landedTrailer); len(values) > 0 {
		var l Landing
		l.read(values[0])
		f.By, f.Branch, f.Commit = "land", l.Branch, string(l.Request)
	}
}

func (r *reporter) flaked(f Flake) {
	r.update(func(rep *Report) {
		all := append([]Flake{f}, slices.DeleteFunc(slices.Clone(rep.Flaky), func(old Flake) bool { return old.Key == f.Key })...)
		all = all[:min(len(all), keepFlakes)]
		for i := range all[min(len(all), flakeOutputs):] {
			all[flakeOutputs+i].Output = ""
		}
		rep.Flaky = all
	})
}

// disproving adds to what is disproved.
func disproving(old, wrong []Disproof) []Disproof {
	all := make([]Disproof, 0, len(old)+len(wrong))
	seen := make(map[EvidenceKey]bool, len(wrong))
	for _, group := range [][]Disproof{wrong, old} {
		for _, d := range group {
			if !seen[d.Key] {
				all = append(all, d)
				seen[d.Key] = true
			}
		}
	}
	// Old passes can still arrive on requests. Only a fresh pass retires a key.
	return all
}

// disproved says whether evidence with a key turned out to be wrong for a stage, and the
// check hasn't passed from nothing on those files since.
func (t *Trib) disproved(stage string, key EvidenceKey) bool {
	if r := t.live; r != nil {
		r.mu.Lock()
		if r.stage == stage {
			r.refreshDisproofs(t.repo)
			all, unreadable := r.report.Disproved, r.unreadable
			r.mu.Unlock()
			return unreadable || disprovedBy(all, key)
		}
		r.mu.Unlock()
	}
	// Only a snapshot with fixed refs can share the combined failures
	// from live progress and the stage's invalidation report.
	saved := t.repo.snapshotReports(stage)
	if saved != nil && saved.disproved != nil {
		return saved.disproved[key]
	}
	rep, _, err := evidenceReport(t.repo, stage, nil)
	if err != nil {
		return true
	}
	if saved == nil {
		return disprovedBy(rep.Disproved, key)
	}
	saved.disproved = make(map[EvidenceKey]bool, len(rep.Disproved))
	for _, d := range rep.Disproved {
		saved.disproved[d.Key] = true
	}
	return saved.disproved[key]
}

func disprovedBy(all []Disproof, key EvidenceKey) bool {
	return slices.ContainsFunc(all, func(d Disproof) bool { return d.Key == key })
}

// doubts says whether a check has to run from nothing, whatever says that it passed.
func (t *Trib) doubts(c plannedCheck) bool {
	return t.live.distrusts(c.name) || t.disproved(c.kind, c.key)
}

// flakes returns the flakes of a stage's checks, newest first: the reported ones, and those
// that evidence on the way to a commit mentions.
func (t *Trib) flakes(head string, stage Stage, reported []Flake) ([]Flake, error) {
	var history []Flake
	if h := t.repo.snapshotPast; h != nil && h.head == head {
		history = h.flakes
	} else {
		past, err := t.repo.past(head)
		if err != nil {
			return nil, err
		}
		history = historyFlakes(past)
	}
	all, known := []Flake{}, map[EvidenceKey]bool{}
	add := func(f Flake) {
		if !known[f.Key] && slices.Contains(stage.Checks, f.Check) {
			known[f.Key] = true
			all = append(all, f)
		}
	}
	for _, f := range reported {
		add(f)
	}
	for _, f := range history {
		add(f)
	}
	slices.SortStableFunc(all, func(a, b Flake) int { return b.Time.Compare(a.Time) })
	return all[:min(len(all), keepFlakes)], nil
}

func historyFlakes(past []*pastCommit) []Flake {
	var flakes []Flake
	for _, c := range past {
		for _, e := range c.proofs {
			if e.failed == 0 || len(e.muted) > 0 {
				continue
			}
			f := Flake{Check: e.check, Key: e.key, Commit: c.sha, By: "commit", Failed: e.failed}
			f.Time = c.when
			f.landing(c.message)
			flakes = append(flakes, f)
		}
	}
	return flakes
}

// Where describes the operation that exposed a flaky check.
func (f Flake) Where() string {
	switch f.By {
	case "land":
		return "while landing " + f.Branch
	case "commit":
		return "before " + short(f.Commit) + " was committed"
	case "clean":
		return "when " + short(f.Commit) + " was checked from nothing"
	}
	return "on " + short(f.Commit)
}

// explain says it in the way of trib explain, for hooks. Nothing has to be mended for the
// work to go on, so trib explain leaves it out.
func (f Flake) explain(stage string, config *Config) Break {
	return Break{Kind: "flaky", Stage: stage, Branch: f.Branch, Commit: f.Commit, Since: &f.Time, Output: f.Output,
		Why:       fmt.Sprintf("%s failed and then passed on the same files, %s", withNames(f.Check, f.Tests, len(f.Tests)), f.Where()),
		Checks:    withTests(brokenChecks(config, []string{f.Check}), failedTests{f.Check: f.Tests}),
		Reproduce: append([]string{"git worktree add --detach ../" + short(f.Commit) + " " + f.Commit, "cd ../" + short(f.Commit)}, commandsOf(config, []string{f.Check})...)}
}
