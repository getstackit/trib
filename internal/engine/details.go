package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/protocol"
)

// refFlag is what a command needs to be about another branch than main.
func refFlag(target string) string {
	if target == "main" {
		return ""
	}
	return " -ref " + quote(target)
}

const reviewRequired = "TRIB checks the pull request again automatically once the review issue is resolved."

// Follow actual holds, not the branch diagram. A parent may be ready, or a
// request may be waiting on a different ancestor than the displayed parent.
func (q *Queue) nextSteps(target string) {
	byName := map[string]*Request{}
	for i := range q.Requests {
		r := &q.Requests[i]
		byName[r.Branch] = r
	}
	ref := refFlag(target)
requests:
	for _, r := range byName {
		if r.State != "held" && r.State != "returned" {
			continue
		}
		if r.Way != nil && r.State == "held" {
			r.Next = fmt.Sprintf("It goes on once %s has landed. If it conflicts then, it is handed back.", r.Way.Branch)
			continue
		}
		seen := map[string]bool{}
		root := r
		for root.BlockedBy != "" && !root.Restack {
			if seen[root.Branch] {
				continue requests
			}
			seen[root.Branch] = true
			parent := byName[root.BlockedBy]
			if parent == nil {
				break
			}
			root = parent
		}

		switch {
		case root.Restack:
			r.Next = fmt.Sprintf("Restack %s with your stacking tool, check the new tip and run trib land%s again.", root.work(), ref)
		case root.BlockedBy != "":
			if q.unlanded.tips[root.BlockedBy] != "" {
				r.Next = "Run trib land" + ref + " on " + q.unlanded.branchOf(root.BlockedBy) + " first."
			}
		case root.State == "returned":
			r.Next = root.returnedStep(target, ref)
		case root.State == "held" && root.consolidated():
			// The hold already explains which members need attention.
			if root != r {
				r.Next = root.Why
			}
		case root.State == "held" && root.Pull != nil && root.Pull.State == "draft":
			r.Next = fmt.Sprintf("Mark %s on %s ready for review.", root.Pull, root.Branch)
		case root.State == "held" && root.Pull != nil && (root.Pull.State == "review" || root.Pull.State == "changed"):
			r.Next = fmt.Sprintf("Get approval for %s on %s. It lands automatically once approved.", root.Pull, root.Branch)
		case root != r && root.State == "held":
			r.Next = root.Branch + " is held. " + root.Why
		case root != r:
			r.Next = fmt.Sprintf("Wait for %s to land. This request stays in the queue.", root.Branch)
		}
	}
}

func (r *Request) returnedStep(target, ref string) string {
	switch {
	case r.consolidated():
		return fmt.Sprintf("Use trib land --stack%s to retry or trib land --stack --abort%s to withdraw before changing the stack.", ref, ref)
	case r.Reason == ReasonChangesRequested && !r.reviewRefused:
		return fmt.Sprintf("Address the feedback on %s, commit the changes and run trib land%s for another review.", r.work(), ref)
	case r.Pull != nil && r.Pull.State == "refused":
		return fmt.Sprintf("Address the requested changes on %s and request another review of %s.", r.Branch, r.Pull)
	case r.Pull.over() && r.Pull.State == "closed":
		return fmt.Sprintf("Reopen %s, or open another one for %s.", r.Pull, r.Branch)
	case r.reviewRefused:
		return reviewRequired
	}
	if stage, ok := strings.CutPrefix(target, protocol.HotfixBranches); ok {
		return fmt.Sprintf("Fix %s and resubmit it with trib land -hotfix %s.", r.work(), quote(stage))
	}
	step := fmt.Sprintf("Run trib explain%s -only %s, fix the branch and resubmit it.", ref, quote(r.work()))
	if r.Of == "" {
		step += fmt.Sprintf(" To retry the same commits on %s, run trib land%s -again.", r.Branch, ref)
	}
	return step
}

// toQueue says why approved work isn't in the queue and how it gets there. The watcher may
// queue approved pull requests by itself, but not all of them, see lander.submitPulls.
func (r Repo) toQueue(q *queueRead, b Branch, target, head string) (string, error) {
	covered := func(member StackPull) bool { return member.Branch == b.Name && member.SHA == b.SHA }
	for _, req := range q.Requests {
		if req.Stack != nil && slices.ContainsFunc(req.Stack.Members, covered) {
			return "", nil // the request says how the whole stack is doing
		}
		if (req.State == QueueStateWaiting || req.State == QueueStateChecking) && q.unlanded.has(req.SHA, b.Name) {
			return fmt.Sprintf("It lands with %s, which is queued and includes it.", req.Branch), nil
		}
	}
	land, pull, open := "trib land"+refFlag(target), b.Pull, q.report.Pulls.Open[b.Name]
	if open.Submit && !pull.Stacked && pull.Into == target {
		return r.queuesItself(q, b, land, head)
	}
	// Whoever knows that the watcher queues approved work has to hear why it leaves this out.
	auto := ""
	if open.Submit && pull.Stacked {
		auto = " The watcher leaves pull requests in a stack to you."
	}
	switch {
	case b.Hotfix != "":
		return fmt.Sprintf("It isn't queued. Run trib land -hotfix %s on %s.", quote(b.Hotfix), b.Name), nil
	case pull.Stacked && pull.Into == target:
		return fmt.Sprintf("It isn't queued.%s Run %s on %s, or %s --stack from the top of its stack to land all of that.", auto, land, b.Name, land), nil
	case pull.Stacked:
		return fmt.Sprintf("It isn't queued.%s Run %s --stack from the top of its stack.", auto, land), nil
	case pull.Into != target:
		then := fmt.Sprintf("run %s on %s", land, b.Name)
		if open.Submit {
			then = "the watcher queues it"
		}
		if q.unlanded.tips[pull.Into] != "" {
			return fmt.Sprintf("It isn't queued, because it goes into %s. Once that has landed, change its base to %s and %s.", pull.Into, target, then), nil
		}
		return fmt.Sprintf("It isn't queued, because it goes into %s. To land it on %s, change its base and %s.", pull.Into, target, then), nil
	}
	if !open.Cancelled.IsZero() {
		return fmt.Sprintf("It isn't queued, because somebody cancelled that on %s. Ask for it there again, or run %s on %s.", pull, land, b.Name), nil
	}
	return fmt.Sprintf("It isn't queued, and approval alone doesn't do that here. Run %s on %s.", land, b.Name), nil
}

// queuesItself is for a pull request that the watcher takes, which it does each time it looks
// at the queue. So this mostly says what keeps it from that.
func (r Repo) queuesItself(q *queueRead, b Branch, land, head string) (string, error) {
	// What lander.submitPull refuses would never get there.
	reverted, err := r.lost(b.SHA, head)
	if err != nil {
		return "", err
	}
	quarantined, err := r.quarantined(b.SHA, head)
	if err != nil {
		return "", err
	}
	switch {
	case reverted != "" || quarantined != "":
		return fmt.Sprintf("It isn't queued, because work on it was taken out again. Run %s on %s to see how to bring that back.", land, b.Name), nil
	case q.Pause.refuses():
		return "It isn't queued, because handing over work is paused. The watcher queues it after trib resume.", nil
	case q.Worker == nil || q.Worker.State == WorkerStateQuiet:
		return "It isn't queued, because the watcher isn't running. It queues this once it is back.", nil
	case q.report.Pulls.Error != "":
		return fmt.Sprintf("It isn't queued, because the watcher can't ask %s about it. It queues this once that works again.", q.report.Pulls.From), nil
	}
	return "It isn't queued yet. The watcher does that by itself.", nil
}
