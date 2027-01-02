package engine

import (
	"maps"
	"slices"
	"time"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// LandingTiming is one timed handover. Older watchers recorded only the total.
type LandingTiming struct {
	Seconds float64
	Phases  *LandingPhases
}

// LandingPhases partitions elapsed wall time through creation of the merge.
type LandingPhases = protocol.LandingPhases

type landingClock struct {
	start        time.Time // beginning of the final batch attempt
	verification time.Duration
	checked      int // the checks that this watcher ran for it
}

// ranChecks counts the checks of a landing that this watcher has an answer to of its own.
func (l *lander) ranChecks(checks []plannedCheck) (n int) {
	for _, c := range checks {
		if c.evidence == "" && !l.recovered[c.key] {
			n++
		}
	}
	return n
}

func (c landingClock) split(handed, now time.Time, gate time.Duration) (time.Duration, LandingPhases) {
	// Round boundaries, then subtract, so the parts add up even for fast landings.
	total := max(0, now.Sub(handed).Round(time.Millisecond))
	before := min(total, max(0, c.start.Sub(handed).Round(time.Millisecond)))
	approval := min(before, max(0, gate.Round(time.Millisecond)))
	verification := min(total-before, max(0, c.verification.Round(time.Millisecond)))
	return total, LandingPhases{Approval: approval, Queue: before - approval, Verification: verification, Merge: total - before - verification}
}

func (l *lander) commitTimed(clock landingClock, tree git.TreeID, head git.CommitID, q Request, together int, run RunID, trailers []string) (string, error) {
	// Main's history says who made each piece of work, without a look at its branch.
	work, err := l.repo.work(string(head), q.SHA)
	if err != nil {
		return "", err
	}
	trailers = append(slices.Clone(trailers), madeBy(work, q.handedBy).trailers()...)
	pulls, err := l.repo.landedPulls(l.report.Pulls, func(sha string) bool {
		return slices.ContainsFunc(work, func(c workCommit) bool { return c.sha == sha })
	})
	if err != nil {
		return "", err
	}
	for _, p := range pulls {
		trailers = append(trailers, p.trailer())
	}
	if by := l.pageReviewer(l.report.Risks[q.SHA].ForHead, q); by != "" {
		trailers = append(trailers, "Trib-Approved-By: "+by+" "+q.SHA)
	}
	waited, p := clock.split(q.Time, time.Now(), l.report.GateWait[q.id()])
	p.Retries = min(p.Queue, l.report.Retried[q.id()].Round(time.Millisecond))
	landed := protocol.Landing{Waited: waited, Together: together, Phases: &p, Run: string(run), ID: string(q.id())}
	// Without this nobody could tell work without a pull request from work of an older trib, or
	// of a project where trib doesn't know. What trib does by itself has none to begin with.
	if l.report.Pulls != nil && q.ordinary() {
		n := len(pulls)
		landed.Pulls = &n
	}
	if isID(l.version) {
		landed.Proof = &protocol.LandingProof{Build: l.version, Checked: clock.checked}
	}
	return l.repo.makeLanding(tree, head, q, trailers, landed)
}

// failedFor adds the time that a run took which failed to what its work has lost that way.
// A run in which nothing failed says nothing about the work, such as one that made way.
func (l *lander) failedFor(a *attempt, began time.Time) {
	if len(a.failed) == 0 {
		return
	}
	took := max(0, time.Since(began))
	retried := maps.Clone(l.report.Retried) // copies of the report share the old one
	if retried == nil {
		retried = map[RequestID]time.Duration{}
	}
	for _, q := range a.work {
		retried[q.id()] += took
	}
	l.report.Retried = retried
}
