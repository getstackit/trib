package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// HealStack hands a corrected parent and its restacked descendants back together.
// It replaces only ordinary, outstanding handovers from the caller. Each new
// request still goes through the watcher's normal approval and evidence checks.
func (t *Trib) HealStack(ctx context.Context, target, top string, preview bool) error {
	parent, head, ref, err := t.ownBranch(ctx, target)
	if err != nil {
		return err
	}
	if err = t.takesNew(target); err != nil {
		return err
	}
	cfg, err := t.repo.config(ref)
	if err != nil {
		return err
	}
	name := cfg.Adapters.Stacks
	if name == "" {
		return errors.New("land -heal needs an adapter for stacks")
	}
	state := t.repo.submissionState(target)
	markers, err := state.markers()
	if err != nil {
		return err
	}
	rep, err := state.report()
	if err != nil {
		return err
	}
	base, err := t.ownRequest(parent, markers)
	if err != nil {
		return err
	}
	if rep.returned(base.id) == nil || base.head == head {
		return fmt.Errorf("commit a fix on the handed-back parent %s before using -heal", parent)
	}
	var queue Queue
	if err = t.repo.repairs(target, &queue, time.Now()); err != nil {
		return err
	}
	work, err := t.repo.work(ref, head)
	if err != nil {
		return err
	}
	if len(work) == 0 {
		return fmt.Errorf("%s already landed", parent)
	}
	if below, err := t.repo.notHandedOver(work, markers, parent, target); err != nil {
		return err
	} else if len(below) > 0 {
		t.tellBelow(below, target)
		return ErrBelow
	}
	q := adapter.RestackRequest{Version: adapter.Version, Ask: "restack", Parent: parent, Commit: head, Top: top}
	var a adapter.RestackAnswer
	if err = t.repo.askSlowly(ctx, 5*time.Minute, "trib-stacks-"+name, q, &a); err != nil {
		return err
	}
	if a.Branches[0].Base != base.head || a.Branches[len(a.Branches)-1].Name != top {
		return fmt.Errorf("the stack through %s wasn't based on the returned %s", top, parent)
	}
	branches := append([]adapter.RestackedBranch{{Name: parent, Before: base.head, After: head}}, a.Branches...)
	var local, remote git.Transaction
	var metadata []git.Ref
	for i, b := range branches {
		if b.Name == target || isHotfixBranch(b.Name) || i > 0 && b.Name == parent {
			return fmt.Errorf("won't rewrite %s", b.Name)
		}
		m, err := t.ownRequest(b.Name, markers)
		if err != nil {
			return err
		}
		// ownRequest already matched the original author and agent. A
		// repair claim can stop a rewrite but can never authorize one.
		claim := queue.repairs.Entries[m.id]
		if claim.Owner != "" && claim.Owner != repairOwner(t.by, m.as) && time.Now().Before(claim.Until) {
			return fmt.Errorf("%s is repairing %s until %s", claim.Owner, b.Name, claim.Until.Format(time.RFC3339))
		}
		delete(queue.repairs.Entries, m.id)
		if m.head != b.Before || rep.Stacks.locked(Request{Branch: b.Name}) != "" {
			return fmt.Errorf("%s changed or is locked, restack by hand", b.Name)
		}
		if i > 0 {
			if err = t.repo.checkRestack(b, branches[i-1].After); err != nil {
				return err
			}
			local = append(local, git.Update(git.Branch(b.Name), b.Before, b.After))
			if b.Ref != "" {
				if b.Ref != "refs/"+name+"/metadata/"+b.Name || slices.Contains([]string{"heads", "tags", "remotes", "trib"}, name) {
					return fmt.Errorf("unexpected metadata ref %q", b.Ref)
				}
				local = append(local, git.Update(git.Ref(b.Ref), b.Old, b.New))
				metadata = append(metadata, git.Ref(b.Ref))
			}
		}
		if err = t.checkLanding(b.After, ref, state); err != nil {
			return err
		}
		if _, _, stuck := t.warnOfConflicts(ctx, target, ref, b.After, b.Name); stuck {
			return ErrConflicts
		}
		if preview && i > 0 {
			fmt.Fprintf(t.out, "%s  %s → restack on %s\n", b.Name, short(b.Before), branches[i-1].Name)
		} else {
			fmt.Fprintf(t.out, "%s  %s → %s\n", b.Name, short(b.Before), short(b.After))
		}
		m.head = b.After
		id, err := t.requestCommit(ctx, target, m, placeTrailer+": "+m.when.Format(time.RFC3339)+"\n")
		if err != nil {
			return err
		}
		remote = append(remote, git.Update(git.Branch(b.Name), b.Before, b.After), git.Update(git.Ref(m.ref), string(m.id), id))
	}
	// A published stack keeps its metadata in sync. Leave local-only metadata local.
	published, err := t.repo.commands().RemoteRefs(ctx, remoteName, metadata...)
	if err != nil {
		return err
	}
	for _, u := range local {
		if id := published[u.Ref]; id != "" {
			if !u.Expects(string(id)) {
				return fmt.Errorf("%s changed on origin, check the stack before trying again", u.Ref)
			}
			remote = append(remote, u)
		}
	}
	if err = t.repo.healReady(ctx, branches, local); err != nil {
		return err
	}
	if preview {
		fmt.Fprintln(t.out, "would replace these branches and requests together. New commits need approval again where required")
		return nil
	}
	// Serialize the handover with pickup in other clones, even if
	// nobody had claimed the repairs when we started.
	update, err := t.repo.repairUpdate(ctx, target, queue.repairs)
	if err != nil {
		return err
	}
	if err = t.repo.commands().Push(ctx, remoteName, append(remote, update)); err != nil {
		return fmt.Errorf("couldn't confirm the stack push. Check trib reconcile before retrying: %w", err)
	}
	// Another worktree may have picked a branch up during the push.
	if err = t.repo.healReady(ctx, branches, local); err == nil {
		_, err = t.repo.commands().Input(ctx, local.UpdateRefInput(), "update-ref", "--no-deref", "--stdin")
	}
	if err != nil {
		return fmt.Errorf("handed over the stack, but couldn't update local branches. Fetch and compare the tips above before continuing: %w", err)
	}
	fmt.Fprintf(t.out, "handed over %s through %s. New commits need approval again where required. Check trib reconcile for progress\n", parent, top)
	return nil
}

// ownRequest rejects ambiguous handovers, even multiple requests from the same branch.
func (t *Trib) ownRequest(name string, markers []marker) (marker, error) {
	var found marker
	for _, m := range markers {
		if m.branch != name {
			continue
		}
		if found.id != "" || m.name != name || m.stack != nil || m.pull != 0 {
			return marker{}, fmt.Errorf("need a single ordinary handover for %s", name)
		}
		found = m
	}
	if found.id == "" {
		return marker{}, fmt.Errorf("%s isn't handed over", name)
	}
	remote, err := t.repo.ref(protocol.Branches + name)
	if err != nil {
		return marker{}, err
	}
	if remote != found.head {
		return marker{}, fmt.Errorf("%s changed on origin since handover", name)
	}
	by, err := t.repo.git("show", "-s", "--format=%an <%ae>", string(found.id))
	if err != nil {
		return marker{}, err
	}
	me, err := t.repo.run("var", "GIT_AUTHOR_IDENT")
	if err != nil {
		return marker{}, err
	}
	if !strings.HasPrefix(me, by+" ") || found.by.Person != t.by.Person || !slices.Equal(found.by.Agents, t.by.Agents) {
		return marker{}, fmt.Errorf("%s was handed over by another author or agent session", name)
	}
	return found, nil
}

func (r Repo) checkRestack(b adapter.RestackedBranch, parent string) error {
	old, err := r.work(b.Base, b.Before)
	if err != nil {
		return err
	}
	next, err := r.work(parent, b.After)
	if err != nil {
		return err
	}
	linear := func(work []workCommit, base string) bool {
		for _, c := range work {
			if len(c.parents) != 1 {
				return false
			}
		}
		return len(work) > 0 && work[len(work)-1].parents[0] == base
	}
	if !linear(old, b.Base) || !linear(next, parent) || len(old) != len(next) {
		return fmt.Errorf("restacking %s would change the chain of commits, check it by hand", b.Name)
	}
	return nil
}

func (r Repo) healReady(ctx context.Context, branches []adapter.RestackedBranch, local git.Transaction) error {
	for i, b := range branches {
		if _, err := r.git("check-ref-format", "refs/heads/"+b.Name); err != nil {
			return err
		}
		if i > 0 {
			w, err := r.commands().Run(ctx, "for-each-ref", "--format=%(worktreepath)", git.Branch(b.Name).String())
			if err != nil {
				return err
			}
			if w != "" {
				return fmt.Errorf("%s is checked out in %s", b.Name, w)
			}
		}
	}
	input := "start\nverify refs/heads/" + branches[0].Name + " " + branches[0].After + "\n" + local.UpdateRefInput() + "prepare\nabort\n"
	_, err := r.commands().Input(ctx, input, "update-ref", "--no-deref", "--stdin")
	return err
}
