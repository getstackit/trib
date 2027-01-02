package engine

import (
	"context"
	"errors"
	"time"
)

// AgentHandover identifies one successful local submission, including
// the marker that distinguishes resubmissions of the same branch and tip.
type AgentHandover struct {
	ID                          RequestID
	Target, Branch, Commit, Dir string
	Agent                       Agent
}

// AgentQueue reads current requests with their verdicts and repair owners.
// A single fetch covers all the local sessions watching this target. A lost
// connection or a compacted event log cannot turn old feedback into new work.
func (t *Reader) AgentQueue(ctx context.Context, target string) (map[RequestID]Request, error) {
	r := t.repo
	if err := r.fetchQueue(ctx, target); err != nil {
		return nil, err
	}
	head, err := r.commit(remoteBranchRef(target))
	if err != nil {
		return nil, err
	}
	requests, err := r.requests(target, head)
	if err != nil {
		return nil, err
	}
	report, err := r.submissionState(target).report()
	if err != nil {
		return nil, err
	}
	if report.Error != "" {
		return nil, errors.New("the queue reported an error")
	}
	q := Queue{Requests: requests}
	for i := range q.Requests {
		report.applyVerdict(&q.Requests[i])
	}
	if err := r.repairs(target, &q, time.Now()); err != nil {
		return nil, err
	}
	found := make(map[RequestID]Request, len(requests))
	for _, req := range q.Requests {
		if req.marker != "" && req.Of == "" {
			found[req.marker] = req
		}
	}
	return found, nil
}
