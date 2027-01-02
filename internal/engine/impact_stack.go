package engine

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
)

type DependentBranch struct {
	Branch   string `json:"branch"`
	Worktree string `json:"worktree,omitempty"`
	Pull     int    `json:"pull,omitempty"`
	Approved bool   `json:"approved,omitempty"`
}

// Local metadata may include unpublished branches. Keep it out of the watcher's
// view of parents and locks, even in a clone used for both tasks.
func (r Repo) localStacks(ctx context.Context, name, target string, branches []string) (map[string]adapter.StackedBranch, error) {
	known := map[string]adapter.StackedBranch{}
	if name == "" || len(branches) == 0 {
		return known, nil
	}
	var answer adapter.StacksAnswer
	if err := r.askAdapter(ctx, "trib-stacks-"+name, adapter.StacksRequest{
		Version: adapter.Version, Ask: "local-stacks", Target: target, Branches: branches,
	}, &answer); err != nil {
		return nil, err
	}
	for _, b := range answer.Branches {
		known[b.Name] = b
	}
	return known, nil
}

func (r Repo) checkoutBranches(ctx context.Context, contains string) (map[string]string, error) {
	args := []string{"for-each-ref", "--format=%(refname:strip=2)%00%(worktreepath)%00"}
	if contains != "" {
		args = append(args, "--contains="+contains)
	}
	raw, err := r.commands().Run(ctx, append(args, "refs/heads/")...)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(raw, "\x00")
	branches := map[string]string{}
	for len(fields) >= 2 {
		branches[strings.TrimPrefix(fields[0], "\n")] = fields[1]
		fields = fields[2:]
	}
	return branches, nil
}

func (r Repo) impactStack(ctx context.Context, p *ImpactPreview, head, name string, q *Queue) error {
	current, err := r.commands().CurrentBranch(ctx)
	if exitCode(err) == 1 || current == p.Target {
		return nil
	}
	if err != nil {
		return err
	}
	paths, err := r.checkoutBranches(ctx, "")
	if err != nil {
		return err
	}
	known, err := r.localStacks(ctx, name, p.Target, slices.Sorted(maps.Keys(paths)))
	if err != nil {
		p.StackWarning = err.Error()
	}
	parents := map[string]string{}
	pulls := map[string]*Pull{}
	if q != nil {
		for _, b := range q.Branches {
			parents[b.Name], pulls[b.Name] = b.On, b.Pull
		}
		for _, b := range q.Requests {
			parents[b.Branch], pulls[b.Branch] = b.On, b.Pull
		}
	}
	for branch, b := range known {
		parents[branch] = b.On
	}
	affected := map[string]bool{current: true}
	if landed, err := r.contains(p.Base, head); err != nil {
		return err
	} else if !landed {
		children, err := r.checkoutBranches(ctx, head)
		if err != nil {
			return err
		}
		for branch := range children {
			affected[branch] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for branch, parent := range parents {
			if !affected[branch] && affected[parent] {
				affected[branch] = true
				changed = true
			}
		}
	}
	delete(affected, current)
	delete(affected, p.Target)
	for _, branch := range slices.Sorted(maps.Keys(affected)) {
		d := DependentBranch{Branch: branch, Worktree: paths[branch], Pull: known[branch].Pull}
		if pr := pulls[branch]; pr != nil {
			d.Pull, d.Approved = pr.Number, pr.State == "approved"
		}
		p.Dependents = append(p.Dependents, d)
	}
	return nil
}
