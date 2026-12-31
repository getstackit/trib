package engine

import (
	"context"
	"slices"
	"time"
)

// QueueImpact names passes on one pending request whose inputs match its
// merge with the target but change if the proposed edit lands first.
type QueueImpact struct {
	Branch string   `json:"branch"`
	SHA    string   `json:"sha"`
	Checks []string `json:"checks"`
}

// Compare each request independently. Stop short of predicting the queue
// order. A conflict or an unavailable prediction leaves the preview useful.
func (t *Trib) impactOnQueue(ctx context.Context, p *ImpactPreview, rules *Config, requests []Request, tips []ConflictComparison, candidate, tree string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var pending []Request
	for _, q := range requests {
		if q.State == QueueStateReturned || len(q.Evidence) == 0 || isHotfixBranch(q.Branch) {
			continue
		}
		if slices.ContainsFunc(tips, func(c ConflictComparison) bool { return c.Branch == q.Branch && c.SHA == q.SHA }) {
			pending = append(pending, q)
		}
	}
	if len(pending) == 0 {
		return
	}
	p.Uncompared = len(pending)
	if candidate == "" {
		var err error
		candidate, err = t.repo.commitTree(ctx, "trib: planned changes\n", tree, p.Base)
		if err != nil {
			return
		}
	}
	merged := t.repo.previewMerge(ctx, p.Base, candidate)
	if merged == "" {
		return
	}
	next, err := t.repo.commitTree(ctx, "trib: predicted landing\n", merged, p.Base, candidate)
	if err != nil {
		return
	}
	target, err := t.repo.tree(p.Base)
	if err != nil {
		return
	}
	for _, q := range pending[:min(16, len(pending))] {
		if ctx.Err() != nil {
			return
		}
		if checks, ok := t.affectedPasses(ctx, rules, q, target, p.Base, next); ok {
			p.Uncompared--
			if len(checks) > 0 {
				p.AtRisk = append(p.AtRisk, QueueImpact{Branch: q.Branch, SHA: q.SHA, Checks: checks})
			}
		}
	}
}

func (t *Trib) affectedPasses(ctx context.Context, rules *Config, q Request, target, base, next string) ([]string, bool) {
	before := t.repo.previewMerge(ctx, base, q.SHA)
	if before == "" {
		return nil, false
	}
	after := t.repo.previewMerge(ctx, next, q.SHA)
	if after == "" {
		return nil, false
	}
	// The queue reports passes against checks as defined on the target.
	// Don't guess when one of the merges changes those definitions.
	settings := t.repo.settingsIDs([]string{target, before, after})
	if settings[target] == "" || settings[target] != settings[before] || settings[target] != settings[after] {
		return nil, false
	}
	stage := rules.Stages[0]
	inputs := t.inputBatch()
	defer inputs.indexes.close()
	var atRisk []string
	for _, name := range q.Passed {
		if ctx.Err() != nil {
			return nil, false
		}
		c := plannedCheck{name: name, Check: rules.Used(stage, name), kind: stage.Name}
		if q.Evidence[name] == "" || t.live.short(name, c.Check) {
			continue
		}
		tip, err := inputs.input(c, q.SHA)
		if err != nil {
			return nil, false
		}
		c.key = tip.key(c)
		if t.doubts(c) {
			continue
		}
		alone, err := inputs.input(c, before)
		if err != nil {
			return nil, false
		}
		if alone.key(c) != c.key {
			continue
		}
		together, err := inputs.input(c, after)
		if err != nil {
			return nil, false
		}
		if together.key(c) != c.key {
			atRisk = append(atRisk, name)
		}
	}
	return atRisk, true
}
