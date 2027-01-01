package engine

// A replacement watcher uses the partitions only to choose work. Even work
// in Ready goes through planLanding and all checks on the assembled tree.
// In particular, an earlier failure cannot count as a confirmation.
type isolationPlan struct {
	Broken    bool            `json:"broken,omitempty"`
	Base      string          `json:"base"`
	From      RunID           `json:"from,omitempty"`
	Size      int             `json:"size,omitempty"`
	Narrowed  bool            `json:"narrowed,omitempty"`
	Suspects  []RequestID     `json:"suspects,omitempty"`
	Cleared   []RequestID     `json:"cleared,omitempty"`
	Ready     []RequestID     `json:"ready,omitempty"`
	Alone     []RequestID     `json:"alone,omitempty"`
	Parts     []isolationPart `json:"parts,omitempty"`
	SplitSize int             `json:"splitSize,omitempty"`
	Rejected  bool            `json:"rejected,omitempty"`
}

type isolationPart struct {
	Requests []RequestID `json:"requests"`
	Checks   []string    `json:"checks,omitempty"`
	From     RunID       `json:"from,omitempty"`
}

func (l *lander) isolation(head string) *isolationPlan {
	if target, ok := l.batch.recovery.(brokenTarget); ok && target.head == head {
		return &isolationPlan{Base: head, Broken: true, From: target.from}
	}
	s, g := l.batch.search(), l.groups
	if !s.active() && (g == nil || !g.recovering) {
		return nil
	}
	byTip := make(map[string]RequestID, len(l.about))
	for id, q := range l.about {
		byTip[q.SHA] = id
	}
	ids := func(tips []string) (out []RequestID) {
		for _, tip := range tips {
			if id := byTip[tip]; id != "" {
				out = append(out, id)
			}
		}
		return out
	}
	plan := &isolationPlan{Base: head, From: s.from, Size: s.size, Narrowed: s.narrowed, Suspects: ids(s.suspects), Cleared: ids(s.cleared)}
	if g != nil && g.recovering {
		plan.Ready, plan.Alone = ids(g.ready), ids(g.alone)
		plan.SplitSize, plan.Rejected = g.splitSize, g.rejected
		for _, r := range g.running {
			if r.ahead == nil && !r.primary() {
				// An interrupted probe must start with the work again.
				plan.Parts = append(plan.Parts, isolationPart{batchIDs(r.work), r.focus, r.run.ID})
			}
		}
		for _, part := range g.split {
			if requests := ids(part.tips); len(requests) > 0 {
				first := l.about[requests[0]]
				plan.Parts = append(plan.Parts, isolationPart{requests, part.checks, g.from[first.SHA]})
			}
		}
	}
	return plan
}

// Restore only after refreshing requests, dependencies and policy. A new
// handover of the same commit does not inherit the previous investigation.
func (l *lander) restoreIsolation(head string, waiting []Request) {
	p := l.resumeSplit
	l.resumeSplit = nil
	if p == nil || p.Base != head || l.hotfix != "" || l.back != nil || l.report.Quarantine.open() {
		return
	}
	if p.Broken {
		l.batch.recovery = brokenTarget{head: head, from: p.From}
		return
	}
	current := make(map[RequestID]string, len(waiting))
	for _, q := range waiting {
		if q.ordinary() && !l.report.Risks[q.SHA].Alone {
			current[q.id()] = q.SHA
		}
	}
	tips := func(ids []RequestID) (out []string) {
		for _, id := range ids {
			if tip := current[id]; tip != "" {
				out = append(out, tip)
				delete(current, id)
			}
		}
		return out
	}
	s := batchSearch{from: p.From, size: p.Size, narrowed: p.Narrowed, suspects: tips(p.Suspects), cleared: tips(p.Cleared)}
	l.batch.setSearch(s)
	g := l.groups
	if g == nil || g.most <= 1 && !g.ahead {
		// A deployment can also turn off parallel splits. Keep the
		// investigation ahead of new arrivals under the serial policy.
		if !s.active() {
			s.size, s.cleared = p.SplitSize, tips(p.Ready)
			s.suspects = tips(p.Alone)
			for _, part := range p.Parts {
				s.suspects = append(s.suspects, tips(part.Requests)...)
				if s.from == "" {
					s.from = part.From
				}
			}
			l.batch.setSearch(s)
		}
		return
	}
	if !g.useful(head, waiting) {
		return
	}
	g.ready, g.alone = tips(p.Ready), tips(p.Alone)
	for _, part := range p.Parts {
		work := tips(part.Requests)
		if len(work) == 0 {
			continue
		}
		g.split = append(g.split, splitPart{tips: work, checks: part.Checks})
		if g.from == nil {
			g.from = map[string]RunID{}
		}
		for _, tip := range work {
			g.from[tip] = part.From
		}
	}
	if s.active() || len(g.split)+len(g.ready)+len(g.alone) > 0 {
		g.recovering, g.splitSize, g.rejected = true, p.SplitSize, p.Rejected
	}
}
