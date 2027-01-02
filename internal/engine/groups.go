package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// groups runs checks on a batch and its predicted successor, and on
// pieces of failed batches. Only the lander can advance the branch.
type groups struct {
	*lander
	most int             // concurrent runs during recovery, including a landing
	ctx  context.Context // ends when trib does, unlike that of a landing
	done bell            // rings when one of them has an answer

	checks      runningChecks
	running     []*group
	ready       []string         // tips that passed in a group, or can't be to blame for one that failed
	passed      map[string]RunID // the run that each tip last passed in
	from        map[string]RunID // the run that failed and has each tip tried again
	split       []splitPart      // parts of groups that failed, to be tried next
	alone       []string         // tips that failed by themselves while nothing says that the checks work
	broken      string           // the newest commit, if checks fail that aren't known to pass there
	sound       []plannedCheck   // checks that pass on the commit that the newest groups build on
	on          string           // which is this one
	ahead       bool             // whether to try work on top of what isn't checked yet
	landedSizes []int            // successful ordinary batches, oldest first
	splitSize   int              // size of the original failed batch, before dividing it
	rejected    bool             // a split proved a request was at fault
	recovering  bool             // handling an earlier failure
	recent      []bool           // which of the last batches passed

	predictionHead string
	predict        bool
	preview        *openBatch
}

// A split only investigates the checks that failed. The assembled landing
// must still satisfy every check, even when all parts passed.
type splitPart struct {
	tips   []string
	checks []string
}

// group is some work whose checks run, on the branch as it was then.
type group struct {
	*attempt
	focus      []string // checks selected for a split, before launching the worker
	checkpoint atomic.Pointer[interruptedBatch]
	merges     mergedBatch
	ahead      *aheadOf // set until what it builds on has landed
	trib       *Trib    // its own, since the landing uses the other one at the same time
	checks     []plannedCheck
	sound      []plannedCheck // those that passed without the work
	why        *failure       // of work that is alone, if this runs its checks without it
	stop       func()
	began      time.Time
	found      *finding // which of the work is to blame, if a quick check showed that
	done       chan struct{}
	err        error
}

// Trial is a group in the report.
type Trial struct {
	Requests []RequestID `json:"requests"`
	Since    time.Time   `json:"since"`
	Run      Run         `json:"run"`
	Ahead    int         `json:"ahead,omitempty"` // how much unlanded work it is tried on top of
}

// useful says whether there is anything to gain now. While the branch needs attention,
// trib goes one step at a time.
func (g *groups) useful(head string, waiting []Request) bool {
	l := g.lander
	return (g.most > 1 || g.ahead) && l.hotfix == "" && l.back == nil && l.report.Stopped == nil && !l.report.Quarantine.open() &&
		head != l.retry.commit && !l.batch.isolating(head) && head != g.broken &&
		!slices.ContainsFunc(waiting, func(q Request) bool {
			_, first := l.first[q.Branch]
			return first || !q.ordinary() // it goes by itself
		})
}

// drop gives up on all of them.
func (g *groups) drop() {
	g.discardPreview()
	for _, r := range g.running {
		r.stop()
	}
	for _, r := range g.running {
		<-r.done
		g.keepGroupPasses(r)
		g.end(r, RunPostponed, ReasonMadeWay, "something else has to be dealt with first")
	}
	g.finishSplit()
	g.running, g.ready, g.split, g.alone, g.from, g.report.Groups = nil, nil, nil, nil, nil, nil
}

// takeAnswers finds out what became of the groups so far, and starts none but to make sure.
func (g *groups) takeAnswers(head string, waiting []Request) error {
	if g.preview != nil && (g.recovering || len(waiting) == 0) {
		g.discardPreview()
	}
	if err := g.settle(head, waiting); err != nil {
		return err
	}
	if err := g.collect(waiting); err != nil {
		return err
	}
	return g.settle(head, waiting) // what one builds on may just have failed
}

// choose starts what there is room for, and returns what to land now. There may be nothing
// yet, although there is work in line.
func (g *groups) choose(head string, waiting []Request) (chosenWork, error) {
	var work []Request
	if err := g.takeAnswers(head, waiting); err != nil {
		return chosenWork{}, err
	}
	waiting = slices.DeleteFunc(slices.Clone(waiting), g.report.blocked)
	gone := func(sha string) bool { return !contains(waiting, sha) }
	g.ready, g.alone = slices.DeleteFunc(g.ready, gone), slices.DeleteFunc(g.alone, gone)
	for i := range g.split {
		g.split[i].tips = slices.DeleteFunc(g.split[i].tips, gone)
	}
	maps.DeleteFunc(g.passed, func(sha string, _ RunID) bool { return gone(sha) })
	g.split = slices.DeleteFunc(g.split, func(part splitPart) bool { return len(part.tips) == 0 })
	search := g.batch.search()
	if g.recovering || len(g.split)+len(g.alone) > 0 || search.active() {
		g.discardPreview()
	}
	if head == g.broken {
		g.drop()
		return pendingWork(head, g.report.apart(g.batch.choose(head, waiting, g.below))), nil
	}
	only := func(tips []string) []Request {
		return slices.DeleteFunc(slices.Clone(waiting), func(q Request) bool { return !slices.Contains(tips, q.SHA) })
	}
	defer g.tell()
	switch {
	case search.active():
		// Groups that passed don't pass together, so they land one after another.
		work = g.report.apart(g.batch.choose(head, waiting, g.below))
	case len(g.alone) > 0:
		work = only(g.alone[:1])
	default:
		work = only(g.ready)
		work = work[:min(len(work), g.batch.maximum())]
	}

	busy := slices.Concat(search.cleared, search.suspects, g.ready, g.alone)
	for _, r := range g.running {
		for _, q := range r.work {
			busy = append(busy, q.SHA)
		}
	}
	for _, q := range work {
		busy = append(busy, q.SHA)
	}
	for _, part := range g.split {
		busy = append(busy, part.tips...)
	}
	rest := slices.DeleteFunc(slices.Clone(waiting), func(q Request) bool { return slices.Contains(busy, q.SHA) })
	room := g.most
	for _, r := range g.running {
		if r.ahead == nil {
			room--
		}
	}
	if len(work) > 0 {
		room--
	}
	for len(g.split) > 0 && room > 0 {
		part := g.split[0]
		g.split = g.split[1:]
		m := merging{lander: g.lander, head: head}
		for _, q := range only(part.tips) {
			if err := m.add(q); err != nil {
				return chosenWork{}, err
			}
		}
		if len(m.merges) > 0 {
			if err := g.beginOn(nil, m, nil, g.newRun(g.source(m.merges.requests()), head), part.checks); err != nil {
				return chosenWork{}, err
			}
			room--
		}
	}
	return g.assemble(head, work, rest)
}

// assemble starts ordinary work only when no split or landing has priority.
func (g *groups) assemble(head string, work, rest []Request) (chosenWork, error) {
	if len(work) > 0 || len(g.split)+len(g.alone) > 0 || g.batch.search().active() {
		return pendingWork(head, work), nil
	}
	if len(g.running) > 0 {
		return chosenWork{}, g.goAhead(head, rest)
	}
	g.finishSplit()
	m, left, err := g.fill(merging{lander: g.lander, head: head}, rest)
	if err != nil || len(m.merges) == 0 {
		return chosenWork{}, err
	}
	if !g.ahead {
		// Only the accepted requests go on to verification. The caller
		// handles conflicts separately, including work left out of the batch.
		return chosenWork{head: m.head, batch: m.merges}, nil
	}
	if err := g.start(m); err != nil {
		return chosenWork{}, err
	}
	return chosenWork{}, g.goAhead(head, left)
}

// primary identifies an ordinary batch, including a successor once
// the predicted parent has landed.
func (r *group) primary() bool {
	return r.ahead == nil && r.why == nil && r.run.From == ""
}

func (g *groups) showPrimary() {
	for _, r := range g.running {
		if r.primary() {
			g.report.ActiveBatch = checkingBatch(r.work, r.began, r.run)
			return
		}
	}
}

// tell puts what is being tried in the report.
func (g *groups) tell() {
	g.report.Groups = nil
	for _, r := range g.running {
		if r.primary() {
			continue
		}
		t := Trial{Requests: batchIDs(r.work), Since: r.began, Run: r.run}
		if r.ahead != nil {
			t.Ahead = len(r.ahead.tips)
		}
		g.report.Groups = append(g.report.Groups, t)
	}
}

// fill takes compatible requests in queue order. A request that conflicts
// or needs a missing parent waits. The risk hook can require a batch of one.
func (g *groups) fill(m merging, waiting []Request) (_ merging, left []Request, err error) {
	limit := g.batch.most()
	for i, q := range waiting {
		if len(m.merges) >= limit {
			left = append(left, waiting[i:]...)
			break
		}
		alone := g.report.Risks[q.SHA].Alone
		n := len(m.merges)
		if !alone || n == 0 {
			if err := m.add(q); err != nil {
				return m, nil, err
			}
		}
		if len(m.merges) == n {
			left = append(left, q)
		} else if alone {
			left = append(left, waiting[i+1:]...)
			break
		}
	}
	return m, left, nil
}

// changes returns the files that each piece of work changes, with one call to git for all
// of it. Those are the ones that its commits change, even if a later one undoes that.
func (r Repo) changes(head string, work []Request) (map[string][]string, error) {
	if len(work) == 0 {
		return nil, nil
	}
	var tips []string
	for _, q := range work {
		tips = append(tips, q.SHA)
	}
	// Include changes introduced by merge resolutions. Two empty fields mark each header
	// since no path can contain it and a file name can start with any other byte.
	out, err := r.log(head, tips, "--diff-merges=combined", "--name-only", "--no-renames", "--no-ext-diff", "-z", "--format=%x00%x00%H %P")
	if err != nil {
		return nil, err
	}
	parents, changes := map[string][]string{}, map[string][]string{}
	commit := ""
	empty := 0
	for f := range strings.SplitSeq(out, "\x00") {
		if f == "" {
			empty++
			continue
		}
		if empty >= 2 {
			ids := strings.Fields(f)
			if len(ids) == 0 || !isID(ids[0]) {
				return nil, fmt.Errorf("unexpected commit in git log: %q", f)
			}
			commit, parents[ids[0]] = ids[0], ids[1:]
		} else {
			if empty == 0 && len(changes[commit]) == 0 {
				f = strings.TrimPrefix(f, "\n")
			}
			changes[commit] = append(changes[commit], f)
		}
		empty = 0
	}
	found := map[string][]string{}
	for _, tip := range tips {
		seen, files := map[string]bool{}, map[string]bool{}
		for next := []string{tip}; len(next) > 0; {
			c := next[len(next)-1]
			next = next[:len(next)-1]
			if _, ok := parents[c]; !ok || seen[c] {
				continue
			}
			seen[c] = true
			for _, f := range changes[c] {
				files[f] = true
			}
			next = append(next, parents[c]...)
		}
		found[tip] = slices.Sorted(maps.Keys(files))
	}
	return found, nil
}

// source returns the run that failed and has this work tried again now, if one did.
func (g *groups) source(work []Request) RunID {
	for _, q := range work {
		if from := g.from[q.SHA]; from != "" {
			return from
		}
	}
	return ""
}

// cameFrom remembers that for work that is tried again. It is empty for work that passed.
func (g *groups) cameFrom(run RunID, work []Request) {
	if g.from == nil {
		g.from = map[string]RunID{}
	}
	for _, q := range work {
		if g.from[q.SHA] = run; run == "" {
			delete(g.from, q.SHA)
		}
	}
}

// end writes down what came of a group.
func (g *groups) end(r *group, state string, reason Reason, why string) {
	if r.primary() {
		g.worker.progress("", nil)
	}
	g.failedFor(r.attempt, r.began)
	e := r.ending()
	e.State, e.Why, e.Reason = state, why, reason
	g.events.record(e)
	if state == RunPassed || r.ahead != nil { // a discarded prediction is not a failed run
		g.cameFrom("", r.work)
	} else {
		g.cameFrom(r.run.ID, r.work)
	}
}

// start runs the checks of a group.
func (g *groups) start(m merging) error {
	return g.begin(m, nil, g.newRun(g.source(m.merges.requests()), m.head))
}

// begin does that in a run. If why is set, it is one piece of work that failed for that, and
// the same checks run without it, to see whether they still work at all.
func (g *groups) begin(m merging, why *failure, run Run) error {
	return g.beginOn(nil, m, why, run, nil)
}

// beginOn is that for a group which may be ahead of its turn.
func (g *groups) beginOn(on *aheadOf, m merging, why *failure, run Run, focus []string) error {
	r := &group{focus: focus, ahead: on, attempt: &attempt{run: run, head: m.head, work: m.merges.requests(), tree: m.merges.tree()}, merges: m.merges, why: why, began: time.Now(), done: make(chan struct{})}
	commit := m.merges.tip()
	var note func(int, func(*CheckStatus))
	if why != nil {
		commit, r.checks = m.head, slices.Clone(why.checks)
		for i := range r.checks {
			in, err := g.input(r.checks[i], commit)
			if err != nil {
				return err
			}
			r.checks[i].key, r.checks[i].evidence, r.checks[i].once = in.key(r.checks[i]), "", false
		}
	} else {
		required, err := g.requirements(m.head, r.tree, r.work)
		if err != nil {
			if on != nil {
				return nil
			}
			// Landing knows what to say about that.
			g.setAside(r)
			return nil
		}
		p, err := required.planAt(g.Trib, commit)
		if err != nil {
			return err
		}
		if len(focus) > 0 {
			// If the stage changed, fall back to testing its full requirements.
			subset := slices.DeleteFunc(slices.Clone(p.checks), func(c plannedCheck) bool { return !slices.Contains(focus, c.name) })
			if len(subset) == len(focus) {
				p.checks = subset
			}
		}
		r.checks = p.checks
		if g.on != r.head && on == nil {
			g.on, g.sound = r.head, nil
		}
		for i, c := range r.checks {
			// Once other work has landed, trib doesn't look at this commit any more.
			if on == nil && !sounds(g.sound, c) && g.passes(r.head, c) {
				g.sound = append(g.sound, c)
			}
			r.checks[i].once = len(r.work) > 1
			r.checks[i].telling = len(r.work) > 1 && pinpoints(c, r.checks)
		}
		if on == nil {
			r.sound = slices.Clone(g.sound)
		}
		g.startRun(r.run, r.work, nil)
		note = g.noteRun(r.run, r.work, p, func(checks []CheckStatus) {
			if run.From != "" {
				return
			}
			if on != nil {
				select {
				case <-on.turn:
				default:
					return
				}
			}
			g.worker.progress(r.work[0].id(), checks)
		})
		if on == nil {
			fmt.Fprintf(g.out, "trying %s\n", describe(r.work))
		} else {
			fmt.Fprintf(g.out, "trying %s ahead of its turn\n", describe(r.work))
		}
	}
	for i := range r.checks {
		r.checks[i].beside = why != nil || run.From != ""
		if on != nil {
			r.checks[i].turn = on.turn
		}
	}
	if r.primary() {
		r.checkpoint.Store(g.recoverChecks(r.attempt, r.checks))
		g.reuseGroupPasses(r.checks)
	}
	t := g.parallelChecks(g.backend)
	r.trib = t
	if why != nil {
		t.history.passed = nil // it has to run
	}
	g.Trib.giveWay()
	ctx, cancel := context.WithCancel(g.ctx)
	r.stop = cancel
	runChecks := checkRun{Trib: t}
	if r.primary() && g.preview != nil {
		runChecks.early = g.takePreview(r)
	}
	if why == nil && run.From == "" && g.canReuseBatch() {
		runChecks.onPass = r.completed
		runChecks.retryTimeouts = len(r.work) > 1
	}
	if why == nil {
		runChecks.shared = &g.checks
		if slices.ContainsFunc(r.checks, func(c plannedCheck) bool { return c.telling }) {
			runChecks.grace = failGrace // what is to blame can be found without the slow ones
		}
	}
	// The queue can change while these checks run. Use the original
	// dependency graph and trees when narrowing a failed run.
	inputs := batchInputs{head: m.head, merges: m.merges, below: map[string][]Request{}}
	for _, q := range r.work {
		inputs.below[q.SHA] = slices.Clone(g.below[q.SHA])
	}
	go func() {
		defer g.done.ring()
		defer close(r.done)
		defer cancel()
		defer runChecks.early.stop()
		_, r.err = runChecks.execute(ctx, commit, r.checks, note)
		if f, failed := errors.AsType[*failure](r.err); failed && why == nil && len(inputs.merges) > 1 && pinpoints(quickest(f.checks), r.checks) {
			// Only the search result survives. If we split later, the current
			// dependencies determine which requests can go first.
			_, found, err := t.isolate(ctx, inputs, f.checks, r.checks)
			if err != nil {
				r.err = err
			}
			r.found = found
		}
	}()
	g.running = append(g.running, r)
	return nil
}

// sounds says whether a check is one of those that pass.
func sounds(sound []plannedCheck, c plannedCheck) bool {
	return slices.ContainsFunc(sound, func(s plannedCheck) bool { return s.name == c.name && s.Equal(c.Check) })
}

// setAside leaves work that failed to the landing, where one piece can stop everything
// if it has to. More than one is tried by itself first.
func (g *groups) setAside(r *group) {
	if len(r.work) == 1 {
		g.alone = append(g.alone, r.work[0].SHA)
		return
	}
	for _, q := range r.work {
		g.split = append(g.split, splitPart{tips: []string{q.SHA}})
	}
}

// collect takes in what the groups found that are done.
func (g *groups) collect(waiting []Request) error {
	var errs []error
	var done []*group
	g.running = slices.DeleteFunc(g.running, func(r *group) bool {
		if r.ahead != nil {
			return false // whatever it found, it is too early to say what that means
		}
		select {
		case <-r.done:
			done = append(done, r)
			return true
		default:
		}
		// Nobody waits for it if all of it was withdrawn or landed some other way.
		if !slices.ContainsFunc(r.work, func(q Request) bool { return contains(waiting, q.SHA) }) {
			r.stop()
		}
		return false
	})
	for _, r := range done {
		if err := g.take(r); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (g *groups) take(r *group) error {
	if r.why != nil {
		r.trib.history.passed = nil // what passed there says nothing new
	}
	g.history.learn(r.trib.history)
	var f *failure
	switch {
	case errors.Is(r.err, context.Canceled):
		g.end(r, RunInterrupted, ReasonRunStopped, "")
		return nil
	case r.why != nil:
		if r.err == nil {
			return g.blame(r)
		} else if !errors.As(r.err, &f) {
			g.end(r, RunInterrupted, ReasonRunError, r.err.Error())
			return r.err
		}
		r.failed = r.why.checks
		g.end(r, RunPostponed, ReasonMainBroken, names(f.checks)[0]+" "+brokenAnyway)
		g.setAside(r) // it may not be the work at all
		return nil
	case r.err == nil:
		if r.run.From == "" {
			g.record(true)
		}
		for _, q := range r.work {
			g.ready = append(g.ready, q.SHA)
			if g.passed == nil {
				g.passed = map[string]RunID{}
			}
			g.passed[q.SHA] = r.run.ID
		}
		g.end(r, RunPassed, "", "")
		return nil
	case !errors.As(r.err, &f):
		g.end(r, RunInterrupted, ReasonRunError, r.err.Error())
		return r.err
	}
	if slices.ContainsFunc(f.checks, func(c plannedCheck) bool { return !sounds(r.sound, c) && !g.passes(r.head, c) }) {
		g.broken, r.failed = r.head, f.checks
		g.end(r, RunPostponed, ReasonVerifyBase, fmt.Sprintf("%s failed, and isn't known to pass at %s", strings.Join(names(f.checks), ", "), short(r.head)))
		return nil
	}
	r.failed = f.checks
	g.recovering = true
	if r.run.From == "" {
		g.record(false)
	}
	if len(r.work) > 1 {
		why := explain(g.branch, r.head, f.checks, nil)
		// One search at a time goes on in the landing. For another one, what is to blame is
		// tried by itself while the rest lands, unless nothing shows that the check works.
		searching := g.batch.search().active()
		if r.found != nil && (r.found.passes || !searching) {
			why += g.accuse(r.attempt, r.found)
		} else {
			var err error
			inputs := batchInputs{head: r.head, merges: r.merges, below: g.below}
			if r.suspects, err = g.suspects(inputs, r.failed); err != nil {
				return err
			}
			if len(r.suspects) == 0 {
				r.suspects = r.work
			}
		}
		g.end(r, RunSplit, "", why)
		if r.narrowed && !searching {
			// The rest lands first, so that what it clashes with is there when that is tried.
			g.batch, _ = g.batch.afterFailedLanding(r.attempt)
		} else {
			g.divide(r.run.ID, r.work, r.suspects, names(f.checks))
		}
		return nil
	}
	m := merging{lander: g.lander, head: r.head, merges: r.merges}
	if !f.twice {
		// Nobody should have to look into a fluke, so see whether that happens again.
		if slices.ContainsFunc(f.checks, func(c plannedCheck) bool { return r.trib.history.failed[c.key].count < 2 }) {
			fmt.Fprintf(g.out, "%s failed, making sure\n", short(r.work[0].SHA))
			g.split = append(g.split, splitPart{tips: []string{r.work[0].SHA}, checks: names(f.checks)})
			g.end(r, RunPostponed, ReasonMakingSure, strings.Join(names(f.checks), ", ")+" failed, and is tried again to make sure")
			return nil
		}
	}
	g.failedFor(r.attempt, r.began) // the run goes on, with checks of its own
	return g.begin(m, f, r.run)
}

// divide has the work that can be to blame for a failure tried in parts, as many as there
// is room for. The rest can land.
func (g *groups) divide(run RunID, work, suspects []Request, checks []string) {
	if g.splitSize == 0 {
		g.splitSize = len(work)
	}
	for _, q := range work {
		if !contains(suspects, q.SHA) {
			g.ready = append(g.ready, q.SHA)
		}
	}
	g.cameFrom(run, work)
	parts := min(len(suspects), max(2, g.most-len(g.running)-len(g.split)))
	fmt.Fprintf(g.out, "%d together failed, trying %d of them in %d parts for %s\n", len(work), len(suspects), parts, strings.Join(checks, ", "))
	for i := range parts {
		var part []string
		for _, q := range suspects[i*len(suspects)/parts : (i+1)*len(suspects)/parts] {
			part = append(part, q.SHA)
		}
		g.split = append(g.split, splitPart{tips: part, checks: checks})
	}
}

// blame hands back work whose checks failed twice with it, and pass without it.
func (g *groups) blame(r *group) error {
	if g.splitSize > 0 {
		g.rejected = true
	}
	r.failed = r.why.checks
	why := explain(g.branch, r.head, r.failed, nil)
	g.end(r, RunFailed, "", why)
	return g.refuse(r.failureVerdict(why, tail(r.why.output)))
}

// news rings when there may be something new to land.
func (g *groups) news() <-chan struct{} {
	if g == nil {
		return nil
	}
	return g.done
}

func (g *groups) finishSplit() {
	// Cleared pieces may have landed while the culprit was still
	// being confirmed. Only a new ordinary batch can earn back the limit.
	if g.rejected {
		g.batch.shrink(g.splitSize)
	}
	g.recovering, g.splitSize, g.rejected = false, 0, false
}
