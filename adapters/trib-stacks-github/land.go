package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

// When a commit is pushed to the base of a stack, GitHub only marks the lowest pull request as
// merged. The others stay open, and as their commits are on the base by then, nothing can
// change that any more. GitHub also refuses to change the base of a pull request in a stack. So
// before a stack lands, it is dissolved and each pull request goes into the target. Then GitHub
// marks all of them as merged. (Tried on 2026-12-24, the documentation doesn't say.)

// nativeStack identifies a GitHub stack that the preview found.
type nativeStack struct {
	Number int
	Pulls  []int
}

func prepare(ctx context.Context, req adapter.PrepareRequest) (adapter.StackPlan, error) {
	if req.Number != 0 {
		return adapter.StackPlan{}, errors.New("this lands the pull requests of a stack themselves, so there is no combined one to go on with. Run trib land --stack where it was handed over")
	}
	repo, err := github.OpenAs(ctx, req.Remote)
	if err != nil {
		return adapter.StackPlan{}, err
	}
	if req.Plan == nil {
		return plan(ctx, repo, req.Target, req.Branch)
	}
	p := *req.Plan
	j, err := openJournal(ctx, repo, req.Target, p)
	if err != nil {
		return p, err
	}
	defer j.close()
	return p, prepareWith(ctx, repo, req.Target, p, j)
}

// prepareWith puts back only confirmed edits if preparation fails.
func prepareWith(ctx context.Context, repo github.Repo, target string, p adapter.StackPlan, j *journal) error {
	if err := flatten(ctx, repo, target, p, j); err != nil {
		notes, undo := restore(ctx, repo, target, p, j)
		if len(notes) != 0 {
			undo = errors.Join(undo, errors.New(strings.Join(notes, "\n")))
		}
		return errors.Join(err, undo)
	}
	return nil
}

// plan follows the bases of the pull requests from the top of a stack down to the target.
func plan(ctx context.Context, repo github.Repo, target, top string) (p adapter.StackPlan, err error) {
	open, err := repo.OpenPulls(ctx)
	if err != nil {
		return p, err
	}
	of := func(branch string) *github.Pull {
		var found *github.Pull
		for _, o := range github.Of(open, branch) {
			if found == nil || found.Stack == nil && o.Stack != nil {
				found = &o
			}
		}
		return found
	}
	for _, o := range open {
		if o.Base.Ref == top {
			return p, fmt.Errorf("#%d is on top of %s and would be left behind. Run this from the top of the stack, or land the branches one by one", o.Number, top)
		}
	}
	seen := map[string]bool{}
	for branch := top; branch != target; {
		if seen[branch] {
			return p, fmt.Errorf("the pull requests go in circles at %s", branch)
		}
		seen[branch] = true
		pull := of(branch)
		if pull == nil {
			if branch == top {
				return p, fmt.Errorf("%s has no open pull request", branch)
			}
			closed, err := repo.ClosedPulls(ctx)
			if err != nil {
				return p, err
			}
			if !slices.ContainsFunc(github.Of(closed, branch), func(c github.Pull) bool { return !c.Merged.IsZero() }) {
				return p, fmt.Errorf("%s is below this and has no open pull request", branch)
			}
			break // it landed before, so the stack starts above it
		}
		p.Members = append(p.Members, adapter.StackMember{Branch: branch, Commit: pull.Head.SHA, Into: pull.Base.Ref, Number: pull.Number, URL: pull.HTMLURL})
		branch = pull.Base.Ref
	}
	slices.Reverse(p.Members)
	var groups []nativeStack
	index := map[int]int{}
	for _, m := range p.Members {
		if stack := of(m.Branch).Stack; stack != nil {
			i, ok := index[stack.Number]
			if !ok {
				i = len(groups)
				index[stack.Number] = i
				groups = append(groups, nativeStack{Number: stack.Number})
			}
			groups[i].Pulls = append(groups[i].Pulls, m.Number)
		}
	}
	if len(groups) != 0 {
		data, err := json.Marshal(groups)
		if err != nil {
			return p, err
		}
		p.Keep = string(data)
	}
	return p, nil
}

func nativeGroups(p adapter.StackPlan) (groups []nativeStack, err error) {
	if p.Keep == "" || p.Keep == "stack" { // older previews had no native stack identity
		return nil, nil
	}
	err = json.Unmarshal([]byte(p.Keep), &groups)
	return groups, err
}

func stackNumber(p pull) int {
	if p.Stack == nil {
		return 0
	}
	return p.Stack.Number
}

func (p pull) matches(m adapter.StackMember) bool {
	return p.Number == m.Number && p.State == "open" && p.Head.SHA == m.Commit &&
		len(github.Of([]github.Pull{p.Pull}, m.Branch)) == 1
}

// flatten checks the entire preview before changing anything. It also rereads each
// PR before touching it because the preview and other members' updates take time.
func flatten(ctx context.Context, repo github.Repo, target string, p adapter.StackPlan, j *journal) error {
	groups, err := nativeGroups(p)
	if err != nil {
		return err
	}
	stackOf := map[int]int{}
	for _, group := range groups {
		if !j.changes.Stacks[group.Number] {
			for _, n := range group.Pulls {
				stackOf[n] = group.Number
			}
		}
	}

	check := func(m adapter.StackMember) (pull, error) {
		now, err := get(ctx, repo, m.Number)
		if err != nil {
			return now, err
		}
		base := m.Into
		if j.changes.Bases[m.Number] {
			base = target
		}
		switch {
		case !now.matches(m):
			err = fmt.Errorf("#%d is no longer open at the previewed head", m.Number)
		case now.Base.Ref != base:
			err = fmt.Errorf("#%d now goes into %s, expected %s", m.Number, now.Base.Ref, base)
		case stackNumber(now) != stackOf[m.Number]:
			err = fmt.Errorf("the GitHub stack of #%d changed since the preview", m.Number)
		}
		return now, err
	}
	needsUnstack := map[int]bool{}
	for _, m := range p.Members {
		if _, err := check(m); err != nil {
			return err
		}
		if n := stackOf[m.Number]; n != 0 && m.Into != target {
			needsUnstack[n] = true
		}
	}
	if len(needsUnstack) > 0 {
		open, err := repo.OpenPulls(ctx)
		if err != nil {
			return err
		}
		for _, group := range groups {
			if !needsUnstack[group.Number] {
				continue
			}
			for _, other := range open {
				if other.Stack != nil && other.Stack.Number == group.Number && stackOf[other.Number] != group.Number {
					return fmt.Errorf("the GitHub stack also contains #%d, which is missing from the preview", other.Number)
				}
			}
			for _, m := range p.Members {
				if stackOf[m.Number] == group.Number {
					if _, err := check(m); err != nil {
						return err
					}
				}
			}
			if err := repo.Send(ctx, http.MethodPost, fmt.Sprintf("/stacks/%d/unstack", group.Number), nil, nil); err != nil {
				return fmt.Errorf("dissolving the stack: %w", err)
			}
			j.changes.Stacks[group.Number] = true
			if err := j.save(); err != nil {
				return err
			}
			for _, n := range group.Pulls {
				delete(stackOf, n)
			}
		}
	}
	for _, m := range p.Members {
		now, err := check(m)
		if err != nil {
			return err
		}
		if now.Base.Ref == target {
			continue
		}
		if err := setBase(ctx, repo, m.Number, target); err != nil {
			return err
		}
		j.changes.Bases[m.Number] = true
		if err := j.save(); err != nil {
			return err
		}
	}
	for _, m := range p.Members {
		if _, err := check(m); err != nil {
			return err
		}
	}
	return nil
}

// restore only undoes the edits this adapter recorded. Changed or closed PRs
// may be someone else's work and can also make it unsafe to recreate a native stack.
func restore(ctx context.Context, repo github.Repo, target string, p adapter.StackPlan, j *journal) (notes []string, err error) {
	groups, err := nativeGroups(p)
	if err != nil {
		return nil, err
	}
	for _, m := range p.Members {
		now, read := get(ctx, repo, m.Number)
		if read != nil {
			err = errors.Join(err, read)
			continue
		}
		switch {
		case !now.matches(m):
			notes = append(notes, fmt.Sprintf("left #%d alone because it changed or closed", m.Number))
		case now.Base.Ref == m.Into:
		case j.changes.Bases[m.Number] && now.Base.Ref == target && now.Stack == nil:
			if patch := setBase(ctx, repo, m.Number, m.Into); patch != nil {
				err = errors.Join(err, patch)
				continue
			}
		default:
			notes = append(notes, fmt.Sprintf("left #%d into %s", m.Number, now.Base.Ref))
		}
		delete(j.changes.Bases, m.Number)
	}
	if err != nil {
		return notes, errors.Join(err, j.save())
	}

	for _, group := range groups {
		if !j.changes.Stacks[group.Number] || len(group.Pulls) < 2 {
			continue
		}
		ready := true
		for _, m := range p.Members {
			if !slices.Contains(group.Pulls, m.Number) {
				continue
			}
			now, err := get(ctx, repo, m.Number)
			if err != nil {
				return notes, errors.Join(err, j.save())
			}
			if !now.matches(m) || now.Base.Ref != m.Into || now.Stack != nil {
				ready = false
				break
			}
		}
		if ready {
			if err := repo.Send(ctx, http.MethodPost, "/stacks", map[string]any{"pull_requests": group.Pulls}, nil); err != nil {
				return notes, errors.Join(fmt.Errorf("making the stack again: %w", err), j.save())
			}
		} else {
			notes = append(notes, fmt.Sprintf("left GitHub stack %d unstacked because its pull requests changed", group.Number))
		}
		delete(j.changes.Stacks, group.Number)
	}
	return notes, j.clear()
}

type pull struct {
	github.Pull
	State string
}

func get(ctx context.Context, repo github.Repo, number int) (p pull, err error) {
	return p, repo.Get(ctx, fmt.Sprintf("/pulls/%d", number), &p)
}

func setBase(ctx context.Context, repo github.Repo, number int, base string) error {
	if err := repo.Send(ctx, http.MethodPatch, fmt.Sprintf("/pulls/%d", number), map[string]any{"base": base}, nil); err != nil {
		return fmt.Errorf("changing the base of #%d to %s: %w", number, base, err)
	}
	return nil
}

// mergedWithin is how long GitHub gets to notice that pull requests are merged.
var mergedWithin = 20 * time.Second

func finish(ctx context.Context, req adapter.FinishRequest) (a adapter.FinishAnswer, err error) {
	repo, err := github.OpenAs(ctx, req.Remote)
	if err != nil {
		return a, err
	}
	j, err := openJournal(ctx, repo, req.Target, req.Plan)
	if err != nil {
		return a, err
	}
	defer j.close()
	return finishWith(ctx, repo, req, j)
}

func finishWith(ctx context.Context, repo github.Repo, req adapter.FinishRequest, j *journal) (a adapter.FinishAnswer, err error) {
	if !req.Landed {
		notes, err := restore(ctx, repo, req.Target, req.Plan, j)
		return adapter.FinishAnswer{Done: err == nil, Why: strings.Join(notes, "\n")}, err
	}
	for until := time.Now().Add(mergedWithin); ; {
		var notes []string
		waiting := false
		for _, m := range req.Plan.Members {
			now, err := get(ctx, repo, m.Number)
			if err != nil {
				return a, err
			}
			if !now.Merged.IsZero() {
				continue
			}
			if now.State == "closed" {
				notes = append(notes, fmt.Sprintf("GitHub shows #%d as closed without merging", m.Number))
			} else {
				notes = append(notes, fmt.Sprintf("GitHub doesn't show #%d as merged yet", m.Number))
				waiting = true
			}
		}
		if !waiting || time.Now().After(until) {
			return adapter.FinishAnswer{Done: true, Why: strings.Join(notes, "\n")}, j.clear()
		}
		select {
		case <-ctx.Done():
			return a, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
