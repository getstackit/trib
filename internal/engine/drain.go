package engine

import (
	"context"
	"maps"
	"slices"
	"time"
)

// turn lets a landing that is already running finish within the configured
// grace period. The rest of Watch still sees cancellation immediately.
func (l *lander) turn(ctx context.Context, ref string) (bool, error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if l.drain <= 0 {
		return l.next(ctx, ref)
	}
	batch, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	go func() {
		select {
		case <-ctx.Done():
		case <-batch.Done():
			return
		}
		timer := time.NewTimer(l.drain)
		defer timer.Stop()
		select {
		case <-timer.C:
			cancel()
		case <-batch.Done():
		}
	}()
	return l.next(batch, ref)
}

// Persist only successful checks from the interrupted attempt. Nothing here
// is a queue decision. Rebuild the merge and re-evaluate policy on restart.
type interruptedBatch struct {
	At       time.Time                     `json:"at"`
	Tree     string                        `json:"tree"`
	Requests []RequestID                   `json:"requests"`
	Passed   map[EvidenceKey]time.Duration `json:"passed"`
	On       map[EvidenceKey]Platform      `json:"on,omitempty"`
	Memory   map[EvidenceKey]Memory        `json:"memory,omitempty"`
}

// keep notes a pass, and pass returns it.
func (b *interruptedBatch) keep(key EvidenceKey, p pastPass) {
	b.Passed[key], b.On[key] = p.took, p.on
	if p.memory > 0 {
		b.Memory[key] = p.memory
	}
}

func (b *interruptedBatch) pass(key EvidenceKey) pastPass {
	return pastPass{took: b.Passed[key], on: b.On[key], memory: b.Memory[key]}
}

func batchIDs(work []Request) []RequestID {
	ids := make([]RequestID, len(work))
	for i, q := range work {
		ids[i] = q.id()
	}
	return ids
}

func progressOf(a *attempt) *interruptedBatch {
	return &interruptedBatch{At: time.Now(), Tree: a.tree, Requests: batchIDs(a.work), Passed: map[EvidenceKey]time.Duration{}, On: map[EvidenceKey]Platform{}, Memory: map[EvidenceKey]Memory{}}
}

func (l *lander) saveChecks(a *attempt, checks []plannedCheck) {
	if l.hotfix != "" || l.clean {
		return
	}
	saved := progressOf(a)
	for _, c := range checks {
		if p, ok := l.history.passed[c.key]; ok && !l.doubts(c) && len(p.muted) == 0 {
			saved.keep(c.key, p)
		}
	}
	if len(saved.Passed) > 0 {
		l.report.Interrupted = saved
	}
}

func (l *lander) recoverChecks(a *attempt, checks []plannedCheck) *interruptedBatch {
	saved := l.report.Interrupted
	l.report.Interrupted = nil
	if saved == nil || l.clean || l.hotfix != "" || saved.Tree != a.tree || !slices.Equal(saved.Requests, batchIDs(a.work)) {
		return nil
	}
	if age := time.Since(saved.At); age < 0 || age > 30*time.Minute {
		return nil
	}
	l.recovered = maps.Clone(l.recovered) // copies of the lander share the old one
	if l.recovered == nil {
		l.recovered = map[EvidenceKey]bool{}
	}
	accepted := progressOf(a)
	accepted.At = saved.At // repeated replacements must not extend the lifetime
	for _, c := range checks {
		if took, ok := saved.Passed[c.key]; ok && took >= 0 && !l.doubts(c) {
			p := saved.pass(c.key)
			if l.passProblem(c, p.on, p.muted) != "" {
				continue
			}
			l.history.recordPass(c.key, p)
			l.recovered[c.key] = true
			accepted.keep(c.key, p)
		}
	}
	if len(accepted.Passed) == 0 {
		return nil
	}
	return accepted
}

// The result collector is the only writer. Publish immutable snapshots so
// normal queue updates can carry progress even before a watcher is replaced.
func (r *group) completed(c plannedCheck, res Result) {
	saved := progressOf(r.attempt)
	if prev := r.checkpoint.Load(); prev != nil {
		saved.At = prev.At
		maps.Copy(saved.Passed, prev.Passed)
		maps.Copy(saved.On, prev.On)
		maps.Copy(saved.Memory, prev.Memory)
	}
	saved.keep(c.key, pastPass{took: res.Run, on: res.on, memory: res.Memory})
	r.checkpoint.Store(saved)
}

// Only the ordinary batch can resume. Probes, split runs and speculative
// successors must be planned anew. A new owner rechecks every evidence key.
func (g *groups) checkpoint() *interruptedBatch {
	for _, r := range g.running {
		if r.primary() {
			return r.checkpoint.Load()
		}
	}
	return nil
}

// A group outlives a landing turn. Shutdown can also arrive between
// turns, while Watch is asleep. Join the checks before the last report.
func (g *groups) interrupt() {
	g.discardPreview()
	for _, r := range g.running {
		r.stop()
	}
	for _, r := range g.running {
		<-r.done
		g.end(r, RunInterrupted, ReasonRunStopped, "")
	}
	if saved := g.checkpoint(); saved != nil && g.report.Interrupted == nil {
		g.report.Interrupted = saved
	}
	g.running, g.report.Groups = nil, nil
	g.report.ActiveBatch = nil
}

func (g *groups) shutdown() {
	g.discardPreview()
	if len(g.running) == 0 {
		return
	}
	g.interrupt()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(g.ctx), 5*time.Second)
	defer cancel()
	if err := g.publish(ctx); err != nil {
		g.logger.Warn("Could not save interrupted checks", "error", err)
	}
}
