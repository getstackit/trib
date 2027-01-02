package engine

import (
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

// queueRead keeps the watcher report alongside the requests it describes.
// Warnings and status can then use the same reviews and stack relationships.
type queueRead struct {
	*Queue
	report *QueueReport
}

// queueProgress skips announcements, branch details and landing history.
func (r Repo) queueProgress(branch, head string) (*queueRead, error) {
	scan, err := r.scan(branch, head)
	if err != nil {
		return nil, err
	}
	read, err := r.readQueue(branch, head, scan)
	if err != nil {
		return nil, err
	}
	for i := range read.Requests {
		req := &read.Requests[i]
		if req.State == QueueStateHeld || req.State == QueueStateReturned {
			if req.Pull, err = r.queuePull(read.report.Pulls, req.Branch, req.SHA); err != nil {
				return nil, err
			}
		}
	}
	read.nextSteps(branch)
	return read, nil
}

func (r Repo) readQueue(branch, head string, scan queueScan) (*queueRead, error) {
	requests := scan.requests
	u, err := r.indexTips(branch, head, scan)
	if err != nil {
		return nil, err
	}
	rep := &QueueReport{}
	if err := r.readReport(protocol.Queue+branch, rep); err != nil {
		return nil, err
	}
	requests, first, _ := rep.inLine(u, requests)
	for i := range requests {
		rep.applyVerdict(&requests[i])
		if f, ok := first[requests[i].Branch]; ok {
			f.Away = nil
			requests[i].First = &f
		}
	}
	worker := r.workerStatus(branch, rep.ActiveBatch)
	q := &Queue{Worker: worker, Stopped: rep.Stopped, Requests: requests, Error: rep.Error, Together: rep.batchSize(len(requests)), unlanded: u}
	if q.Pause, err = r.pause(branch); err != nil {
		return nil, err
	} else if !q.Pause.any() {
		q.Pause = nil
	}
	return &queueRead{q, rep}, nil
}

func (r Repo) queuePull(pulls *Pulls, branch, sha string) (*Pull, error) {
	if p, err := r.pull(pulls, branch, sha); err != nil || p != nil {
		return p, err
	}
	return r.closed(pulls, branch, sha)
}

func (r Repo) queue(branch, head string) (*Queue, error) {
	q, err := r.queueDetails(branch, head)
	if err != nil {
		return nil, err
	}
	if q.Landed, err = r.landings(head, "", keepTimings); err != nil {
		return nil, err
	}
	return q, nil
}

// queueDetails leaves recent landings to the caller. A snapshot can read
// them with its commit history. Include announcements before indexing
// dependencies since they can add tips.
func (r Repo) queueDetails(branch, head string) (*Queue, error) {
	scan, err := r.scan(branch, head)
	if err != nil {
		return nil, err
	}
	if err := scan.showAnnouncements(r); err != nil {
		return nil, err
	}
	read, err := r.readQueue(branch, head, scan)
	if err != nil {
		return nil, err
	}
	q, rep, u := read.Queue, read.report, read.unlanded
	for i := range q.Requests {
		req := &q.Requests[i]
		req.On, req.OnSource = u.on(req.Branch, rep.Stacks)
		req.Makers = madeBy(u.own(req.SHA, req.On), req.handedBy).or(req.Author)
		if req.Pull, err = r.queuePull(rep.Pulls, req.Branch, req.SHA); err != nil {
			return nil, err
		}
		if req.State == QueueStateHeld && req.Reason == ReasonNeedsApproval && req.Risk != nil && req.Risk.PageReview {
			if cfg, err := r.config(head); err == nil && len(cfg.Approval) == 0 {
				if target, ok := req.reviewTarget(branch, head, *req.Risk, rep.Pulls); ok &&
					(req.Pull == nil && req.AboutPull == 0 || req.Pull != nil && req.Pull.State == "review" && req.AboutPull == target.Pull) {
					req.Review = &target
				}
			}
		}
		if req.Stack, err = r.stackOf(u, head, *req, rep.Pulls); err != nil {
			return nil, err
		}
	}
	q.nextSteps(branch)
	asksForReview := func(branch string) bool {
		if rep.Pulls == nil {
			return false
		}
		pull, open := rep.Pulls.Open[branch]
		return open && !pull.Draft
	}
	q.Branches = u.pendingBranches(asksForReview)
	for i := range q.Branches {
		b := &q.Branches[i]
		b.On, b.OnSource = u.on(b.Name, rep.Stacks)
		b.Makers = madeBy(u.own(b.SHA, b.On), b.Makers).or(b.Author)
		if b.Pull, err = r.queuePull(rep.Pulls, b.Name, b.SHA); err != nil {
			return nil, err
		}
		if b.Pull.over() && b.Started != nil && b.Started.After(*b.Pull.Ended) {
			b.Pull = nil // somebody has begun again
		}
		if b.Pull != nil && b.Pull.State == "approved" {
			if b.Next, err = r.toQueue(read, *b, branch, head); err != nil {
				return nil, err
			}
		}
	}
	if rep.Stacks != nil {
		q.Stacks = &rep.Stacks.StackSource
	}
	if rep.Pulls != nil {
		q.Forge = &rep.Pulls.ForgeSource
	}
	if f := rep.Quarantine; f.open() || f != nil && len(f.Out) > 0 && time.Since(*f.Ended) < showQuarantine {
		q.Quarantine = f
	}
	return q, nil
}
