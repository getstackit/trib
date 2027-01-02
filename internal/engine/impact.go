package engine

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/config"
)

// ImpactPreview describes either edits to named files on the target or the
// local tree as it would be committed, including work already on this branch.
type ImpactPreview struct {
	Dependents   []DependentBranch    `json:"dependents,omitempty"`
	StackWarning string               `json:"stack_warning,omitempty"`
	Target       string               `json:"target"`
	Base         string               `json:"base"`
	Planned      bool                 `json:"planned"`
	Files        []string             `json:"files"`
	Stage        string               `json:"stage"`
	Checks       []ImpactCheck        `json:"checks"`
	Approval     []string             `json:"approval,omitempty"`
	ReviewPulls  bool                 `json:"review_pulls,omitempty"`
	Overlaps     []ConflictComparison `json:"overlaps,omitempty"`
	AtRisk       []QueueImpact        `json:"at_risk,omitempty"`
	Uncompared   int                  `json:"uncompared,omitempty"`
	Graph        *GraphAdvice         `json:"graph,omitempty"`
	Restack      string               `json:"restack,omitempty"`
}

type ImpactCheck struct {
	Name           string  `json:"name"`
	Affected       bool    `json:"affected"`
	Reuse          string  `json:"reuse,omitempty"` // commit or "local", only for actual work
	TypicalSeconds float64 `json:"typical_seconds,omitempty"`
	RunsOn         string  `json:"runs_on,omitempty"`
}

// Impact uses the same input selection, evidence and doubt rules as commit.
// Nothing runs and the watcher may still need checks on the eventual merge.
func (t *Trib) Impact(ctx context.Context, branch string, paths []string) (*ImpactPreview, error) {
	return t.impact(ctx, branch, paths, false, nil)
}

// ImpactWithGraph adds advice without changing check or evidence selection.
func (t *Trib) ImpactWithGraph(ctx context.Context, branch string, paths []string) (*ImpactPreview, error) {
	return t.impact(ctx, branch, paths, true, nil)
}

// ImpactWithDriver lets the caller try a comma-separated list of drivers before adopting it on the target.
func (t *Trib) ImpactWithDriver(ctx context.Context, branch string, paths []string, driver string) (*ImpactPreview, error) {
	drivers := strings.Split(driver, ",")
	if err := config.ValidateGraphDrivers(drivers); err != nil {
		return nil, err
	}
	return t.impact(ctx, branch, paths, true, drivers)
}

func (t *Trib) impact(ctx context.Context, branch string, paths []string, graph bool, drivers []string) (*ImpactPreview, error) {
	s, err := t.Snapshot(ctx, branch)
	if err != nil {
		return nil, err
	}
	target := s.Commits[0].SHA
	r := t.repo
	rules, err := r.config(target)
	if err != nil {
		return nil, err
	}
	head, err := r.commit("HEAD")
	if err != nil {
		return nil, err
	}
	tips, err := t.previewTips(ctx, s, head)
	if err != nil {
		return nil, err
	}
	p := &ImpactPreview{Target: s.Branch, Base: target, Planned: len(paths) > 0, ReviewPulls: rules.Adapters.Forge != ""}
	base, after, settings := target, "", rules
	var candidate string
	if p.Planned {
		after, err = r.impactTree(ctx, target, paths)
		if err != nil {
			return nil, err
		}
	} else {
		staged, err := t.staging(CommitOptions{Try: true})
		if err != nil {
			return nil, err
		}
		base, err = r.commands().Run(ctx, "merge-base", target, staged.head)
		if err != nil {
			return nil, fmt.Errorf("finding the common history with %s: %w", branch, err)
		}
		after, settings = staged.tree, staged.config
		candidate, err = r.commitTree(ctx, "trib: preview staged changes\n", after, staged.head)
		if err != nil {
			return nil, err
		}
		if err := r.compareAll(ctx, candidate, tips.Against, true); err != nil {
			return nil, err
		}
		p.Restack = tips.Restack
		if err := r.impactStack(ctx, p, head, rules.Adapters.Stacks, s.Queue); err != nil {
			return nil, err
		}
	}
	p.Files, err = r.impactFiles(ctx, base, after, nil)
	if err != nil {
		return nil, err
	}
	if len(rules.Approval) > 0 {
		p.Approval, err = r.impactFiles(ctx, base, after, rules.Approval)
		if err != nil {
			return nil, err
		}
		if slices.Contains(p.Files, config.File) && !slices.Contains(p.Approval, config.File) {
			p.Approval = append(p.Approval, config.File)
		}
	}
	for i, c := range tips.Against {
		if p.Planned {
			if i == 0 {
				continue
			}
			base, err := r.commands().Run(ctx, "merge-base", target, c.SHA)
			if exitCode(err) == 1 {
				c.Unrelated = true
			} else if err != nil {
				return nil, err
			} else {
				files, err := r.impactFiles(ctx, base, c.SHA, nil)
				if err != nil {
					return nil, err
				}
				for _, file := range files {
					if slices.Contains(p.Files, file) {
						c.Shared = append(c.Shared, file)
					}
				}
			}
		}
		if c.Unrelated || len(c.Shared)+len(c.Conflicts) > 0 {
			p.Overlaps = append(p.Overlaps, c)
		}
	}
	before := rules
	if !p.Planned {
		before, err = r.config(base)
		if err != nil {
			return nil, err
		}
	}
	task := t.watchTask(t.backend)
	task.mutes.of(branch)
	if err := task.impactChecks(p, before, settings, base, after, head, branch, s.Stages[0].Timings); err != nil {
		return nil, err
	}
	if s.Queue != nil && len(p.Files) != 0 {
		task.impactOnQueue(ctx, p, rules, s.Queue.Requests, tips.Against, candidate, after)
	}
	if graph {
		// A staged change may describe tasks, but cannot select an executable.
		if len(drivers) == 0 {
			drivers = rules.Adapters.Graph
		}
		p.Graph = task.graphAdvice(ctx, p, settings, after, drivers)
	}
	return p, ctx.Err()
}

func (t *Trib) impactChecks(p *ImpactPreview, before, after *Config, base, tree, head, branch string, timings []Timing) error {
	stage := after.Stages[0]
	p.Stage = stage.Name
	t.live = &reporter{}
	t.live.open(t.repo, stage.Name, false)
	old, err := t.planChecks(before, before.Stages[0], base, nil)
	if err != nil {
		return err
	}
	var found passes
	var history checkHistory
	if !p.Planned {
		found, _, err = t.evidenceBeyond(head, branch)
		if err != nil {
			return err
		}
		history, err = t.repo.remembered()
		if err != nil {
			return err
		}
	}
	checks, err := t.planChecks(after, stage, tree, found)
	if err != nil {
		return err
	}
	for _, c := range checks {
		same := slices.ContainsFunc(old, func(o plannedCheck) bool { return o.name == c.name && o.key == c.key })
		check := ImpactCheck{Name: c.name, Affected: !same, TypicalSeconds: typicalDuration(c.name, timings), RunsOn: c.RunsOn}
		if !p.Planned && !t.doubts(c) {
			check.Reuse = c.evidence
			if check.Reuse == "" && t.canCarry(history, c) {
				check.Reuse = "local"
			}
		}
		p.Checks = append(p.Checks, check)
	}
	return nil
}

// A throwaway index lets the real planner answer even for files which don't
// exist yet, including glob exclusions, mise settings and dependent steps.
func (r Repo) impactTree(ctx context.Context, target string, paths []string) (string, error) {
	dir, err := os.MkdirTemp("", "trib-impact-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	run := func(input string, args ...string) (string, error) {
		return r.commands().RunEnv(ctx, []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}, input, args...)
	}
	if _, err := run("", "read-tree", target); err != nil {
		return "", err
	}
	blob, err := run("trib impact "+target, "hash-object", "-w", "--stdin")
	if err != nil {
		return "", err
	}
	var entries strings.Builder
	for _, name := range paths {
		name = strings.TrimSuffix(strings.TrimPrefix(name, "./"), "/")
		if !fs.ValidPath(name) || name == "." || strings.ContainsRune(name, 0) {
			return "", fmt.Errorf("name a file from the repository root, got %q", name)
		}
		list, err := run("", "--literal-pathspecs", "ls-files", "-z", "--", name)
		if err != nil {
			return "", err
		}
		if list == "" {
			list = name + "\x00"
		}
		for file := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
			fmt.Fprintf(&entries, "100644 %s\t%s\x00", blob, file)
		}
	}
	if _, err := run(entries.String(), "update-index", "-z", "--index-info"); err != nil {
		return "", err
	}
	return run("", "write-tree")
}

func (r Repo) impactFiles(ctx context.Context, base, after string, approval []string) ([]string, error) {
	args := []string{"diff", "--no-ext-diff", "--name-only", "--no-renames", "-z", base, after, "--"}
	args = append(args, pathspecs(approval)...)
	out, err := r.commands().Run(ctx, args...)
	if err != nil {
		return nil, err
	}
	files := []string{}
	for f := range strings.SplitSeq(out, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}
