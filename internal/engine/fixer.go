package engine

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// Keep dispatch attempts separate from the renewable claims. Even older
// clients can give a repair back without erasing its dispatch history.
type fixAttempt struct {
	Branch string    `json:"branch"`
	Time   time.Time `json:"time"`
}

type fixHistory struct {
	Updates map[RequestID]fixAttempt `json:"updates"`
	ID      string                   `json:"id"`
	head    string
}

func (r Repo) fixHistory(target string) (fixHistory, error) {
	ref := protocol.Branches + protocol.FixBranch(target)
	h := fixHistory{Updates: map[RequestID]fixAttempt{}}
	id, err := r.ref(ref)
	if err != nil || id == "" {
		return h, err
	}
	h.head = id
	if err := r.readReportAt(ref, id, &h); err != nil {
		return h, err
	}
	if h.Updates == nil || h.ID == "" {
		return h, errors.New("invalid fixer history")
	}
	return h, nil
}

func (h fixHistory) hold(req Request, now time.Time, limit int) string {
	if _, sent := h.Updates[req.id()]; sent {
		return "a repair was already dispatched"
	}
	count := 0
	for _, a := range h.Updates {
		if a.Branch == req.Branch && now.Sub(a.Time) < 24*time.Hour {
			count++
		}
	}
	if count >= limit {
		return "daily repair limit reached"
	}
	return ""
}

func (r Repo) recordFix(ctx context.Context, target string, history fixHistory, req Request, claim Repair, q *Queue) error {
	// Never retry an uncertain launch. Retain old keys while their requests
	// can still be selected, even after the daily budget resets.
	now := time.Now().UTC()
	for id, attempt := range history.Updates {
		if now.Sub(attempt.Time) < 24*time.Hour {
			continue
		}
		live := false
		for _, other := range q.Requests {
			if other.id() == id {
				live = true
				break
			}
		}
		if !live {
			delete(history.Updates, id)
		}
	}
	history.Updates[req.id()] = fixAttempt{Branch: req.Branch, Time: now}
	history.ID = rand.Text()
	data, err := json.Marshal(history)
	if err != nil {
		return err
	}
	next, err := r.reportCommit(ctx, "Dispatch a repair", string(data))
	if err != nil {
		return err
	}
	tx := git.Update(git.Branch(protocol.FixBranch(target)), history.head, next)
	return r.saveRepair(ctx, target, q, req, claim, tx)
}

type FixOptions struct {
	Adapter string
	Limit   int
	Preview bool
}

func (o FixOptions) Validate() error {
	if !config.ValidName(o.Adapter) || len(o.Adapter) > 100 || o.Limit < 1 {
		return errors.New("fix needs an adapter name and a positive -limit")
	}
	return nil
}

// FixNext runs outside the watcher, on an operator's machine. Only the
// operator chooses the program. Failed check output is never a command.
func (t *Trib) FixNext(ctx context.Context, target string, o FixOptions) error {
	if err := o.Validate(); err != nil {
		return err
	}
	program := "trib-fix-" + o.Adapter
	q, err := t.repairQueue(ctx, target)
	if err != nil {
		return err
	}
	if q.Stopped != nil || q.Error != "" {
		return errors.New("repair dispatch suspended while the queue is stopped or in error")
	}
	history, err := t.repo.fixHistory(target)
	if err != nil {
		return err
	}
	for _, req := range q.Requests {
		if req.Repair == nil || !req.Repair.Available || !req.repairable() || req.Pull != nil && req.Pull.State != "approved" {
			continue
		}
		now := time.Now().UTC()
		if why := history.hold(req, now, o.Limit); why != "" {
			fmt.Fprintf(t.out, "%s needs a person: %s, see trib explain -only %s\n", req.Branch, why, quote(req.Branch))
			continue
		}
		head, err := t.repo.commit(remoteBranchRef(target))
		if err != nil {
			return err
		}
		cfg, err := t.repo.config(head)
		if err != nil {
			return err
		}
		card := t.handedBack(remoteName+"/"+target, req, cfg).Card()
		data, err := json.Marshal(card)
		if err != nil {
			return err
		}
		if o.Preview {
			fmt.Fprintf(t.out, "would send %s to %s\n%s\n", req.Branch, program, data)
			return nil
		}
		if _, err := exec.LookPath(program); err != nil {
			return err
		}
		claim := Repair{Request: req.id(), Owner: "fix/" + o.Adapter + "/" + rand.Text(), Until: now.Add(RepairTime)}
		if err := t.repo.recordFix(ctx, target, history, req, claim, q); err != nil {
			return err
		}
		input := adapter.FixRequest{Version: adapter.Version, Ask: "fix", Target: target, Branch: req.Branch, Commit: req.SHA, Request: string(req.id()), Owner: claim.Owner, Until: claim.Until, Card: data}
		var answer adapter.FixAnswer
		if err := t.repo.askAdapter(ctx, program, input, &answer); err != nil {
			return fmt.Errorf("unknown dispatch outcome for %s, check %s before reassigning: %w", req.Branch, program, err)
		}
		if !answer.Accepted {
			return fmt.Errorf("%s declined %s, release the claim with trib release -by %s %s", program, req.Branch, claim.Owner, quote(req.Branch))
		}
		fmt.Fprintf(t.out, "sent %s at %s to %s, claimed by %s until %s\n", req.Branch, short(req.SHA), program, claim.Owner, claim.Until.Format(time.RFC3339))
		return nil
	}
	return ErrNoRepair
}
