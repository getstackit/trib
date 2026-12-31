package engine

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// A repair is a promise to look at one handover. It grants no right to
// change the branch, bypass a check or approve a pull request.
type Repair struct {
	Request   RequestID `json:"request"`
	Owner     string    `json:"owner,omitempty"`
	Until     time.Time `json:"until,omitzero"`
	Available bool      `json:"available"`
}

const RepairTime = 30 * time.Minute

// Keep one leased ref per target. A write can only replace the exact
// report we read. Old claims cannot follow a resubmission of the same SHA.
type repairBook struct {
	head string
	// Give even identical concurrent writes distinct IDs. Git treats a push
	// of the current ID as successful without consulting its lease.
	Update  string               `json:"update"`
	Entries map[RequestID]Repair `json:"entries"`
}

func repairOwner(m Makers, name string) string {
	if len(m.Agents) > 0 && m.Agents[0].Session != "" {
		return m.Agents[0].Name + "/" + m.Agents[0].Session
	}
	return cmp.Or(m.Person, name)
}

func (r Repo) repairs(target string, q *Queue, now time.Time) error {
	ref := protocol.Branches + protocol.RepairBranch(target)
	id, err := r.ref(ref)
	if err != nil {
		return err
	}
	book := &repairBook{head: id, Entries: map[RequestID]Repair{}}
	if id != "" {
		if err := r.readReportAt(ref, id, book); err != nil {
			return err
		}
		if book.Entries == nil || book.Update == "" {
			return errors.New("invalid repair claims")
		}
	}
	for key, entry := range book.Entries {
		if entry.Request != key {
			return errors.New("inconsistent repair claims")
		}
	}
	q.repairs = book
	for i := range q.Requests {
		req := &q.Requests[i]
		if req.State != QueueStateReturned || req.marker == "" {
			continue
		}
		entry, ok := book.Entries[req.id()]
		if !ok {
			entry = Repair{Request: req.id(), Owner: repairOwner(req.handedBy, req.handedAs), Until: req.Since.Add(RepairTime)}
		}
		entry.Available = entry.Owner == "" || !now.Before(entry.Until)
		req.Repair = &entry
	}
	return nil
}

// RepairOptions selects a returned request by name, or the first one free.
type RepairOptions struct {
	Branch, By    string
	Next, Release bool
	Duration      time.Duration
}

const ErrNoRepair RejectionError = "no matching work available to repair"

func (t *Trib) repairQueue(ctx context.Context, target string) (*Queue, error) {
	s, err := t.Snapshot(ctx, target)
	if err != nil {
		return nil, err
	}
	if s.Queue == nil {
		return nil, errors.New("repairs need a remote named origin")
	}
	if s.Queue.repairs == nil {
		return nil, errors.New("could not read repair claims")
	}
	return s.Queue, nil
}

func (t *Trib) Failures(ctx context.Context, target string) ([]Request, error) {
	q, err := t.repairQueue(ctx, target)
	if err != nil {
		return nil, err
	}
	out := []Request{}
	for _, req := range q.Requests {
		if req.Repair != nil {
			out = append(out, req)
		}
	}
	return out, nil
}

func (t *Trib) ChangeRepair(ctx context.Context, target string, o RepairOptions) (Request, error) {
	if o.Next == (o.Branch != "") || o.Next && o.Release {
		return Request{}, errors.New("give one branch or use claim -next")
	}
	if o.Duration <= 0 || o.Duration > 24*time.Hour {
		return Request{}, errors.New("claim duration must be positive and at most 24h")
	}
	owner := strings.TrimSpace(o.By)
	if owner == "" {
		if len(t.by.Agents) > 0 && t.by.Agents[0].Session == "" {
			return Request{}, errors.New("use -by or set TRIB_SESSION to identify the agent doing the repair")
		}
		who, _ := t.repo.git("var", "GIT_AUTHOR_IDENT")
		who, _, _ = strings.Cut(who, " <")
		owner = repairOwner(t.by, who)
	}
	if owner == "" || len(owner) > 256 || strings.ContainsAny(owner, "\r\n\x00") {
		return Request{}, errors.New("give a short owner with -by")
	}
	q, err := t.repairQueue(ctx, target)
	if err != nil {
		return Request{}, err
	}
	for _, req := range q.Requests {
		if req.Repair == nil || !o.Next && req.Branch != o.Branch {
			continue
		}
		claim := *req.Repair
		if o.Next && (!claim.Available || !req.repairable()) {
			continue
		}
		if !claim.Available && claim.Owner != owner {
			return Request{}, fmt.Errorf("%w: %s has %s until %s", ErrNoRepair, claim.Owner, req.Branch, claim.Until.Format(time.RFC3339))
		}
		if o.Release {
			if claim.Available {
				return Request{}, ErrNoRepair
			}
			claim.Owner, claim.Until, claim.Available = "", time.Time{}, true
		} else {
			claim.Owner, claim.Until, claim.Available = owner, time.Now().UTC().Add(o.Duration), false
		}
		if err := t.repo.saveRepair(ctx, target, q, req, claim); err != nil {
			return Request{}, err
		}
		req.Repair = &claim
		return req, nil
	}
	return Request{}, ErrNoRepair
}

// A person can name other failures explicitly. Never send a request for
// approval, a closed pull, or an infrastructure outage to a spare agent.
func (q Request) repairable() bool {
	return (q.Reason == ReasonCheckFailed || q.Reason == ReasonConflict) && !q.Pull.over() && q.Of == "" && !q.Combines
}

func (r Repo) saveRepair(ctx context.Context, target string, q *Queue, req Request, claim Repair, extra ...git.RefUpdate) error {
	book := q.repairs
	// Retain entries even for temporarily held work. Only discard expired
	// records after the marker has gone.
	for id, old := range book.Entries {
		if !time.Now().Before(old.Until) && !slices.ContainsFunc(q.Requests, func(x Request) bool { return x.id() == id }) {
			delete(book.Entries, id)
		}
	}
	book.Entries[req.id()] = claim
	update, err := r.repairUpdate(ctx, target, book)
	if err != nil {
		return err
	}
	marker := git.Ref(req.markerRef)
	refs, err := r.commands().RemoteRefs(ctx, remoteName, marker)
	if err != nil {
		return err
	}
	if string(refs[marker]) != string(req.id()) {
		return fmt.Errorf("%w: the request changed", ErrNoRepair)
	}
	if err := r.commands().Push(ctx, remoteName, append(git.Transaction{update}, extra...)); err != nil {
		return fmt.Errorf("could not confirm claim update, check trib failures before trying again: %w", err)
	}
	// A successful lease only covers the claims. Recheck the handover
	// after publication, including the tip if launching a repair agent.
	branch := git.Branch(req.work())
	refs, err = r.commands().RemoteRefs(ctx, remoteName, marker, branch, update.Ref)
	if err != nil {
		return err
	}
	if string(refs[marker]) != string(req.id()) || string(refs[update.Ref]) != update.Target() || len(extra) > 0 && string(refs[branch]) != req.SHA {
		return fmt.Errorf("%s changed while claiming it, check trib failures", req.Branch)
	}
	if !claim.Available && !time.Now().Before(claim.Until) {
		return fmt.Errorf("%w: the claim already expired", ErrNoRepair)
	}
	return nil
}

func (r Repo) repairUpdate(ctx context.Context, target string, book *repairBook) (git.RefUpdate, error) {
	book.Update = rand.Text()
	data, err := json.Marshal(book)
	if err != nil {
		return git.RefUpdate{}, err
	}
	var parents []string
	if book.head != "" {
		parents = []string{book.head}
	}
	next, err := r.reportCommit(ctx, "Update repair claims", string(data), parents...)
	if err != nil {
		return git.RefUpdate{}, err
	}
	return git.Update(git.Branch(protocol.RepairBranch(target)), book.head, next), nil
}
