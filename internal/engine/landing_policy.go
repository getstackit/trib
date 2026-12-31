package engine

// A watcher-generated revert or restore has no submission to guard. It must
// be published with its report, even when it also brings back a hotfix.
func (q Request) generated() bool { return q.reverts != "" || len(q.restores) > 0 }

// A hotfix coming back to main has priority over even explicitly prioritized work.
func (q Request) bringsHotfix() bool { return len(q.mends) > 0 }

// Ordinary work can wait behind a repair. The destination is independent:
// a submission to a hotfix branch can itself be an ordinary request.
func (q Request) ordinary() bool { return !q.generated() && !q.bringsHotfix() }

func (l *lander) usesRisk(q Request) bool { return l.hotfix == "" && q.ordinary() }

// Neither a repair nor a hotfix may be set aside for other work.
func (l *lander) canStepAside(q Request) bool {
	return l.hotfix == "" && l.report.Stopped == nil && q.ordinary()
}

// Hotfix and clean runs must start without partial results from other batches.
func (l *lander) canReuseBatch() bool { return l.hotfix == "" && !l.clean }

// A normal submission can still land after more commits are pushed on top.
// Forge submissions, combined stacks and stage hotfixes need the exact tip.
func (l *lander) needsExactTip(q Request) bool {
	return q.autoPull != 0 || q.consolidated() || l.hotfix != ""
}
