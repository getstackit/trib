package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// pullTrailer names a pull request. A request that trib made for one has only its number, and a
// landing has who approved it too, see LandedPull.
const pullTrailer = "Trib-Pull"

// selected fails closed if the adapter stopped answering or the pull was
// replaced. Normal approval rules still apply to the entire proposed merge.
func (l *lander) selected(q Request) bool {
	p := l.report.Pulls
	if p == nil || p.Error != "" {
		return false
	}
	a := p.Open[q.Branch]
	return a.Submit && a.Number == q.autoPull && a.Head == q.SHA && a.Into == l.branch && !a.Draft && !a.Stacked
}

// submitPulls only creates a request. It never pushes the source branch,
// checks out a PR or replaces a manual submission. The next fetch sees it.
func (l *lander) submitPulls(ctx context.Context, ref string, u *unlanded, requests []Request) {
	p := l.report.Pulls
	if l.hotfix != "" || p == nil || p.Error != "" || ctx.Err() != nil {
		return
	}
	var withdrawn []staleRequest
	for _, q := range requests {
		if q.autoPull != 0 && !l.selected(q) || l.cancelled(q) {
			tip := q.SHA
			if q.Of != "" {
				tip = u.tips[q.Of]
			}
			withdrawn = append(withdrawn, staleRequest{branch: q.work(), ref: q.markerRef, id: q.marker, tip: tip})
		}
	}
	l.cleanRequests(ctx, withdrawn)
	if l.report.Pause.refuses() {
		return
	}
	for _, q := range requests {
		if l.wantsAgain(q) {
			if err := l.handOverAgain(ctx, q); err != nil {
				fmt.Fprintf(l.out, "could not queue %s again: %v\n", q.Branch, err)
			}
		}
	}
	for _, branch := range slices.Sorted(maps.Keys(p.Open)) {
		a := p.Open[branch]
		if !a.Submit || a.Head == "" || a.Head != u.tips[branch] || branch == l.branch || isHotfixBranch(branch) || contains(requests, a.Head) || slices.ContainsFunc(requests, func(q Request) bool { return q.work() == branch }) {
			continue
		}
		if !l.selected(Request{Branch: branch, SHA: a.Head, autoPull: a.Number}) {
			continue
		}
		pull, err := l.repo.pull(p, branch, a.Head)
		if err != nil || pull == nil || pull.State != "approved" {
			continue
		}
		if err := l.submitPull(ctx, ref, branch, a, pull); err != nil {
			fmt.Fprintf(l.out, "could not queue %s: %v\n", pull, err)
		}
	}
}

// cancelled says whether a person asked on its pull request to take work out of the queue, after
// it was handed over. A stack that lands at once has trib land --stack --abort for that.
func (l *lander) cancelled(q Request) bool {
	p := l.report.Pulls
	if p == nil || q.marker == "" || q.consolidated() {
		return false
	}
	a := p.Open[q.work()]
	return a.Into == l.branch && !a.Cancelled.IsZero() && !q.Time.After(a.Cancelled)
}

// wantsAgain says whether a person asked for another try on the pull request of work that was
// handed back. That counts once, since the new request is newer than what they said.
func (l *lander) wantsAgain(q Request) bool {
	a := l.report.Pulls.Open[q.Branch]
	return q.marker != "" && !q.consolidated() && l.report.returned(q.id()) != nil && !l.cancelled(q) &&
		a.Into == l.branch && a.Head == q.SHA && !a.Again.IsZero() && !q.Time.After(a.Again)
}

// handOverAgain replaces a request by one that says the same. The verdict was about the old one.
func (l *lander) handOverAgain(ctx context.Context, q Request) error {
	message, err := l.repo.git("show", "--no-patch", "--format=%B", string(q.marker))
	if err != nil {
		return err
	}
	var kept []string
	for line := range strings.Lines(strings.TrimSpace(message)) {
		// Its place in line was from the first try.
		if name, _, _ := strings.Cut(line, ":"); name != submittedTrailer && name != placeTrailer {
			kept = append(kept, strings.TrimRight(line, "\n"))
		}
	}
	if !slices.Contains(kept, "") {
		kept = append(kept, "")
	}
	id, err := l.repo.emptyCommit(ctx, q.SHA, strings.Join(append(kept, submittedNow()), "\n")+"\n")
	if err != nil {
		return err
	}
	return l.repo.commands().Push(ctx, remoteName, git.Transaction{git.Update(git.Ref(q.markerRef), string(q.marker), id)})
}

func (l *lander) submitPull(ctx context.Context, ref, branch string, a adapter.Pull, pull *Pull) error {
	head := a.Head
	if err := l.checkLanding(head, ref, l.repo.submissionState(l.branch)); err != nil {
		return err
	}
	notice, err := l.repo.notice(branch)
	if err != nil || notice != nil && notice.dropped && notice.head == head && !a.Again.After(notice.when) {
		return err
	}
	title := strings.Join(strings.Fields(pull.Title), " ")
	if title == "" {
		title = pull.String()
	}
	msg := fmt.Sprintf("%s\n\n%s: %d\n", title, pullTrailer, pull.Number)
	id, err := l.repo.emptyCommit(ctx, head, msg)
	if err != nil {
		return err
	}
	tx := git.Transaction{git.Update(git.Ref(protocol.RequestPrefix(l.branch)+branch), "", id)}
	if notice != nil {
		tx = append(tx, git.Delete(git.Ref(notice.ref), notice.id))
	}
	return l.repo.commands().Push(ctx, remoteName, tx)
}
