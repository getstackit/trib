package engine

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"time"
)

// An open batch never owns a request. The queue still chooses the actual
// batch when the current one lands. A preview can supply individual passes
// to that decision, never a failure, a merge commit or a batch verdict.
type openBatch struct {
	base   string
	parent RunID
	tips   []RequestID
	checks earlyChecks
}

type earlyChecks map[string]*earlyCheck

type earlyCheck struct {
	check   plannedCheck
	limit   time.Duration
	started time.Time
	stop    context.CancelFunc
	turn    chan struct{}
	done    chan struct{}
	result  Result // published by closing done
}

func (g *groups) configurePrediction(head string) {
	if g.predictionHead == head {
		return
	}
	if _, ok := g.backend.(*Pool); !ok {
		return
	}
	config, err := g.repo.config(head)
	enabled := err == nil && config.PredictChecks && !g.clean && g.hotfix == ""
	if err == nil {
		g.predictionHead = head
	}
	if enabled == g.predict {
		return
	}
	g.discardPreview()
	g.predict = enabled
	g.ahead = enabled || g.Trib.ahead
	if w := g.worker; w != nil {
		w.mu.Lock()
		w.predict = enabled
		w.changed()
		w.mu.Unlock()
	}
}

func (checks earlyChecks) stop() {
	for _, job := range checks {
		job.stop()
	}
	for _, job := range checks {
		<-job.done
	}
}

func (g *groups) discardPreview() {
	if g.preview != nil {
		g.preview.checks.stop()
		g.preview = nil
	}
}

func (g *groups) tryPreview(head string, waiting []Request) {
	if len(g.running) != 1 || !g.running[0].primary() || len(waiting) == 0 || g.recovering || len(g.report.Probing) > 0 || !g.promising() {
		g.discardPreview()
		return
	}
	below := g.running[0]
	if below.head != head || len(below.checks) == 0 {
		g.discardPreview()
		return
	}
	if g.preview != nil && g.preview.parent != below.run.ID {
		g.discardPreview()
	}
	pool := g.backend.(*Pool)
	tips := batchIDs(waiting)
	if g.preview != nil {
		if slices.Equal(tips, g.preview.tips) {
			return
		}
	} else if !pool.spareFor(StageName(below.checks[0].kind)) {
		return
	}
	select {
	case <-below.done:
		return
	default:
	}
	m, _, err := g.fill(merging{lander: g.lander, head: below.merges.tip(), on: below.work}, waiting)
	if err != nil || len(m.merges) == 0 {
		g.discardPreview()
		return
	}
	config, err := g.repo.config(m.merges.tree())
	if err != nil {
		g.discardPreview()
		return
	}
	stage, err := g.stageFor(config, m.head, m.merges.requests())
	if err != nil || stage.Environment != "" {
		g.discardPreview()
		return
	}
	commit := m.merges.tip()
	plan, err := g.planCommit(commit, config, stage, m.merges.requests()...)
	if err != nil {
		g.discardPreview()
		return
	}
	if g.preview != nil {
		// Do not chase a moving queue. Stop checks whose inputs changed
		// and leave their replacements for ordinary verification.
		g.preview.tips = tips
		g.preview.checks.retain(plan.checks)
		return
	}
	p := &openBatch{base: below.tree, parent: below.run.ID, tips: tips, checks: earlyChecks{}}
	g.preview = p
	slices.SortStableFunc(plan.checks, func(a, b plannedCheck) int { return cmp.Compare(b.typical, a.typical) })
	for _, c := range plan.checks {
		if c.evidence != "" || c.outside || c.Builds != "" || len(c.Needs) > 0 || c.second || g.doubts(c) || g.history.failed[c.key].count > 0 {
			continue
		}
		// Landing the current batch will already supply its own passes.
		if _, ok := g.history.passed[c.key]; ok || slices.ContainsFunc(below.checks, func(b plannedCheck) bool {
			return b.key == c.key
		}) {
			continue
		}
		if !pool.spareFor(StageName(c.kind)) {
			break
		}
		select {
		case <-below.done:
			return
		default:
		}
		e := &earlyCheck{check: c, started: time.Now(), turn: make(chan struct{}), done: make(chan struct{})}
		c.turn = e.turn
		job, err := g.job(g.ctx, c, commit)
		if err != nil || len(job.Muted) > 0 {
			continue
		}
		job.Keep, job.Once = true, true
		e.limit = job.Limit
		ctx, stop := context.WithCancel(g.ctx)
		e.stop = stop
		task := pool.startIdle(ctx, job.scheduled())
		if task == nil {
			stop()
			continue
		}
		p.checks[c.name] = e
		go func() {
			defer close(e.done)
			defer stop()
			result, err := pool.waitResult(task, job.scheduled(), io.Discard)
			if err == nil && ctx.Err() == nil && result.Passed() && result.First == "" && result.Late == 0 && len(result.Muted) == 0 {
				e.result = result
			}
		}()
	}
	if len(p.checks) > 0 {
		fmt.Fprintf(g.out, "trying %d checks while the next batch is open\n", len(p.checks))
	}
}

func (checks earlyChecks) retain(plan []plannedCheck) {
	for name, job := range checks {
		old := job.check
		if !slices.ContainsFunc(plan, func(c plannedCheck) bool {
			return c.name == name && c.kind == old.kind && c.key == old.key && c.evidence == "" && c.Equal(old.Check) &&
				c.Limit == old.Limit && c.Tests == old.Tests && c.Anywhere == old.Anywhere && !c.outside && !c.second
		}) {
			job.stop()
			<-job.done
			delete(checks, name)
		}
	}
}

// Transfer sole ownership to the new primary. Only now do its jobs get
// foreground priority. Interrupted or unsuccessful jobs run normally.
func (g *groups) takePreview(r *group) earlyChecks {
	p := g.preview
	g.preview = nil
	tree, err := g.repo.tree(r.head)
	if err != nil || tree != p.base || g.recovering {
		p.checks.stop()
		return nil
	}
	p.checks.retain(r.checks)
	for name, e := range p.checks {
		if _, ok := g.history.passed[e.check.key]; ok || g.history.failed[e.check.key].count > 0 || g.doubts(e.check) {
			e.stop()
			<-e.done
			delete(p.checks, name)
			continue
		}
		close(e.turn)
	}
	return p.checks
}

func (e *earlyCheck) pass(ctx context.Context, t *Trib, c plannedCheck) (Result, bool) {
	select {
	case <-ctx.Done():
		return Result{}, false
	case <-e.done:
	}
	res := e.result
	if !res.Passed() || res.on == "" || time.Since(e.started) > 30*time.Minute || t.doubts(c) || t.passProblem(c, res.on, res.Muted) != "" {
		return Result{}, false
	}
	return res, true
}
