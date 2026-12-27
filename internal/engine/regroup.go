package engine

import "time"

// Bound the history even when every configuration introduces new check names.
const maxRegroupedChecks = 256

// A discarded group leaves no verdict. Only keep individual fresh passes
// until a newly planned check can compare its own inputs and policy.
type groupPass struct {
	at    time.Time
	stage string
	asks  string
	limit time.Duration
	key   EvidenceKey
	pass  pastPass
}

// Called after joining the group. Unlike history.learn, this never imports
// the group's inherited history, failures, or answers from isolation probes.
func (g *groups) keepGroupPasses(r *group) {
	saved := r.checkpoint.Load()
	if saved == nil || r.why != nil || r.run.From != "" || g.clean || g.hotfix != "" {
		return
	}
	for _, c := range r.checks {
		took, ok := saved.Passed[c.key]
		if !ok || took < 0 || g.recovered[c.key] || g.doubts(c) || r.trib.history.failed[c.key].count != 0 {
			continue
		}
		if g.regrouped == nil || len(g.regrouped) >= maxRegroupedChecks {
			g.regrouped = make(map[string]groupPass)
		}
		g.regrouped[c.name] = groupPass{
			at: saved.At, stage: c.kind, asks: c.Asks(), limit: c.Limit, key: c.key,
			pass: pastPass{took: took, on: saved.On[c.key]},
		}
	}
}

// A changed batch may still select the same files for one check. Import
// only an exact match into normal watcher history, never a request verdict.
func (l *lander) reuseGroupPasses(checks []plannedCheck) {
	if len(l.regrouped) == 0 || l.clean || l.hotfix != "" || l.back != nil {
		return
	}
	for _, c := range checks {
		p, ok := l.regrouped[c.name]
		if !ok || c.outside || c.second || c.evidence != "" || p.key != c.key || p.stage != c.kind ||
			p.asks != c.Asks() || p.limit != c.Limit {
			continue
		}
		delete(l.regrouped, c.name)
		if age := time.Since(p.at); age < 0 || age > 30*time.Minute {
			continue
		}
		if _, seen := l.history.passed[c.key]; seen || l.history.failed[c.key].count != 0 || l.doubts(c) {
			continue
		}
		if !c.acceptsPlatform(p.pass.on, platformsOf(l.backend, c.kind)) {
			continue
		}
		l.history.recordPass(c.key, p.pass)
	}
}
