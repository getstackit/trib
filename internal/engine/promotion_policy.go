package engine

import (
	"fmt"
	"maps"
	"time"
)

// A request expires while waiting for acceptance. Once accepted, the
// deployment has its own deadlines and retrying must not start it again.
func (a Ask) fresh(now time.Time) bool {
	age := now.Sub(a.Time)
	return age >= -AskFresh && age <= AskFresh
}

func (a Ask) sameChange(b Ask) bool {
	return a.From == b.From && a.Commit == b.Commit && maps.Equal(a.With, b.With)
}

// resume returns the request to follow when somebody repeats a promotion.
// A later refusal can leave the original deployment running.
func (r PromotionReport) resume(id string, latest, requested Ask) string {
	if id != "" && r.answer(id).ID == "" && latest.fresh(requested.Time) && latest.sameChange(requested) {
		return id
	}
	if active := r.active(); active != nil && active.sameChange(requested) {
		return active.ID
	}
	return ""
}

func (r PromotionReport) alreadyRuns(a Ask) bool {
	last := r.lastDeployment()
	return a.From == a.Commit && last != nil && last.State == PromotionStateDone && len(r.Strays) == 0
}

// The environment tag can lag the deployment report. Only the stage
// observing this version can report its checks or suggest a rollback.
func (p Promotion) verification(s *StageSnapshot, progress *pollProgress) (bool, error) {
	stage, commit := s.Name, short(p.Commit)
	if s.Environment == nil {
		return true, fmt.Errorf("%s no longer has an environment", stage)
	}
	if running := s.Environment.Running; running != p.Commit {
		last := s.Environment.LastDeployment()
		replaced := last != nil && last.ID != p.ID && last.Commit == running && last.State == PromotionStateDone
		if running != "" && (running != p.From || replaced) {
			return true, fmt.Errorf("%s now runs %s, so trib can't confirm the checks of %s there", stage, short(running), commit)
		}
		progress.say(fmt.Sprintf("waiting for %s to report %s", stage, commit))
		return false, nil
	}
	switch {
	case s.State == StageStateFailed:
		fmt.Fprintf(progress.out, "%s runs %s, but it fails its checks there; trib explain has the output\n", stage, commit)
		if p.From != "" && p.From != p.Commit {
			fmt.Fprintf(progress.out, "to go back:\n  trib promote -from %s %s %s\n", commit, stage, short(p.From))
		}
		return true, ErrChecksFailed
	case s.State == StageStateWaiting && s.Waiting != "":
		fmt.Fprintf(progress.out, "%s runs %s; it hasn't passed there yet: %s\n", stage, commit, s.Waiting)
		return true, nil
	case s.State == StageStatePassed:
		fmt.Fprintf(progress.out, "%s runs %s, and it passed there\n", stage, commit)
		return true, nil
	}
	progress.say(fmt.Sprintf("%s runs %s, and trib is checking it", stage, commit))
	return false, nil
}
