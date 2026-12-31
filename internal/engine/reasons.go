package engine

import "strings"

// Older reports predate Reason. Only those need the original wording.
func (v Verdict) branchBroken() bool {
	return v.Reason == ReasonMainBroken || v.Reason == "" && strings.Contains(v.Why, brokenAnyway)
}

func (e Event) conflict() bool {
	return e.Reason == ReasonConflict || e.Reason == "" && strings.HasPrefix(e.Why, "conflicts with ")
}

// Reason says in one word why work waits or came back, or why something ended, for programs.
// Why says it for people, and its wording can change. EVENTS.md explains each of these.
type Reason string

const (
	// What work waits for that a person has to do.
	ReasonNeedsApproval    Reason = "needs-approval"
	ReasonDraft            Reason = "draft"
	ReasonNeedsPull        Reason = "needs-pull-request"
	ReasonChangesRequested Reason = "changes-requested"
	ReasonPullClosed       Reason = "pull-request-closed"
	ReasonPullBase         Reason = "pull-request-base"
	ReasonNewerCommits     Reason = "newer-commits"
	ReasonStackChanged     Reason = "stack-changed"
	ReasonNotHandedOver    Reason = "branch-not-handed-over"
	ReasonBranchCameBack   Reason = "branch-came-back"
	ReasonNeedsRestack     Reason = "needs-restack"
	ReasonPaused           Reason = "paused"
	ReasonLocked           Reason = "locked"

	// What it waits for that ends by itself.
	ReasonPullUnknown Reason = "pull-request-unknown"
	ReasonBranchFirst Reason = "branch-lands-first"
	ReasonMakesWay    Reason = "makes-way"
	ReasonMakingSure  Reason = "making-sure"
	ReasonNoAnswer    Reason = "no-answer"
	ReasonQuarantine  Reason = "quarantine"
	ReasonRiskUnknown Reason = "risk-unknown"

	// Why it came back.
	ReasonConflict    Reason = "conflict"
	ReasonCheckFailed Reason = "check-failed"
	ReasonMainBroken  Reason = "branch-broken"
	ReasonConfig      Reason = "config"
	ReasonHotfixRules Reason = "hotfix-rules"

	// Why a landing ended without an answer, or its branch is gone.
	ReasonHandedOverAgain Reason = "handed-over-again"
	ReasonBranchChanged   Reason = "branch-changed"
	ReasonBranchDeleted   Reason = "branch-deleted"
	ReasonAlreadyThere    Reason = "already-there"
	ReasonTakenBack       Reason = "taken-back"

	// Why a run had to wait or stop.
	ReasonRunError    Reason = "run-error"
	ReasonBaseChanged Reason = "base-changed"
	ReasonVerifyBase  Reason = "verify-base"

	// Why a check didn't get to its end. If another one failed, it is ReasonCheckFailed.
	ReasonLostWorker Reason = "lost-worker"
	ReasonMadeWay    Reason = "made-way"
	ReasonRunEnded   Reason = "run-ended"
	ReasonStageMoved Reason = "stage-moved"
	ReasonRunStopped Reason = "run-stopped"
)

// reason is why a run that failed hands its work back.
func (a *attempt) reason() Reason {
	switch {
	case len(a.failed) == 0:
		return ReasonConfig
	case len(a.before) > 0:
		return ReasonMainBroken
	}
	return ReasonCheckFailed
}

// reason is that for ApprovalReason.
func (p *Pull) reason() Reason {
	switch p.State {
	case "draft":
		return ReasonDraft
	case "refused":
		return ReasonChangesRequested
	}
	return ReasonNeedsApproval
}
