package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// ReconcileScope reads the task across clones. Keep active tips that disappear
// during a wait from being counted as successes just because older work landed.
func (t *Reader) ReconcileScope(ctx context.Context, target, scope string, wait time.Duration) ([]BranchProgress, error) {
	if !validScope(scope) || wait < 0 {
		return nil, errors.New("use a nonempty scope and a nonnegative wait")
	}
	if wait > 0 {
		shared, err := t.repo.hasRemote()
		if err != nil {
			return nil, err
		}
		if t.local || !shared {
			return nil, errors.New("waiting for a scope needs a remote")
		}
	}
	until := time.Now().Add(wait)
	var previous []BranchProgress
	for {
		rows, err := t.scopeSnapshot(ctx, target, scope)
		if err != nil {
			return rows, err
		}
		if err := t.repo.checkScopeProgress(scope, previous, rows); err != nil {
			return rows, err
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("no work found for scope %q", scope)
		}
		if wait == 0 {
			return rows, nil
		}
		pending := false
		for _, r := range rows {
			if r.State == string(QueueStateReturned) {
				return rows, ErrReturned
			}
			if r.State != "landed" {
				pending = true
			}
		}
		if !pending {
			return rows, nil
		}
		remaining := time.Until(until)
		if remaining <= 0 {
			return rows, PendingError("work in this scope is still pending")
		}
		previous = rows
		pause(ctx, min(3*time.Second, remaining))
		if ctx.Err() != nil {
			return rows, ctx.Err()
		}
	}
}

// A later tip must account for the work we saw. A different landing on
// the same branch is insufficient when the branch was reset or reused.
func (r Repo) checkScopeProgress(scope string, previous, rows []BranchProgress) error {
next:
	for _, old := range previous {
		if old.State == "landed" {
			continue
		}
		for _, row := range rows {
			if row.Branch != old.Branch {
				continue
			}
			if row.SHA == old.SHA {
				continue next
			}
			ok, err := r.contains(row.SHA, old.SHA)
			if err != nil {
				return err
			}
			if ok {
				continue next
			}
		}
		return fmt.Errorf("%s at %s disappeared from scope %q before its landing was confirmed", old.Branch, short(old.SHA), scope)
	}
	return nil
}

func (t *Reader) scopeSnapshot(ctx context.Context, target, scope string) ([]BranchProgress, error) {
	ref, _, err := t.sync(ctx, target)
	if err != nil {
		return nil, err
	}
	head, err := t.repo.commit(ref)
	if err != nil {
		return nil, err
	}
	q, err := t.repo.queueProgress(target, head)
	if err != nil {
		return nil, err
	}
	notices, err := t.repo.announcements("")
	if err != nil {
		return nil, err
	}
	var rows []BranchProgress
	type tip struct{ name, sha string }
	seen := map[tip]bool{}
	for _, r := range q.Requests {
		name := r.work()
		seen[tip{name, r.SHA}] = true
		if r.Scope == scope {
			row := q.progress(r)
			row.Branch = name
			rows = append(rows, row)
		}
	}
	for branch, n := range notices {
		if n.dropped || n.scope == "" {
			continue
		}
		sha, err := t.repo.ref(protocol.Branches + branch)
		if err != nil {
			return nil, err
		}
		if sha == "" || seen[tip{branch, sha}] {
			continue
		}
		seen[tip{branch, sha}] = true
		if n.scope == scope {
			rows = append(rows, BranchProgress{Branch: branch, SHA: sha, State: "unsubmitted"})
		}
	}
	// Match complete parsed fields, including the recorded second parent. A
	// mention in a subject or a similarly named scope isn't a landing.
	raw, err := t.repo.commands().Run(ctx, "log", "--first-parent", "--fixed-strings", "--grep= scope="+scope, "--format=%P%x00"+trailers(landedTrailer), head, "--")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(raw) {
		parents, trailer, _ := strings.Cut(line, "\x00")
		ids := strings.Fields(parents)
		l := protocol.ParseLanding(trailer)
		if len(ids) != 2 || l.Request != ids[1] || l.Scope != scope {
			continue
		}
		branch := strings.TrimSuffix(l.Branch, earlierName("", l.Request))
		if !seen[tip{branch, l.Request}] {
			rows = append(rows, BranchProgress{Branch: branch, SHA: l.Request, State: "landed"})
			seen[tip{branch, l.Request}] = true
		}
	}
	config, err := t.repo.config(head)
	if err != nil {
		return rows, err
	}
	if name := config.Adapters.Stacks; name != "" {
		branches, err := t.repo.checkoutBranches(ctx, "")
		if err != nil {
			return rows, err
		}
		local, err := t.repo.localStacks(ctx, name, target, slices.Sorted(maps.Keys(branches)))
		if err != nil {
			return rows, fmt.Errorf("scope %q may be incomplete: %w", scope, err)
		}
		for branch, b := range local {
			if _, ok := branches[branch]; !ok || b.Scope != scope || branch == target {
				continue
			}
			sha, err := t.repo.ref(git.Branch(branch).String())
			if err != nil {
				return rows, err
			}
			if sha == "" || seen[tip{branch, sha}] {
				continue
			}
			landed, err := t.repo.contains(head, sha)
			if err != nil {
				return rows, err
			}
			if !landed {
				rows = append(rows, BranchProgress{Branch: branch, SHA: sha, State: "unsubmitted"})
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b BranchProgress) int { return cmp.Compare(a.Branch, b.Branch) })
	return rows, nil
}
