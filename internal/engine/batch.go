package engine

import (
	"math"
	"slices"
)

// batchPolicy tracks how much work to try together on one target branch.
type batchPolicy struct {
	ceiling  int           // zero uses DefaultBatch, negative removes the ceiling
	limit    int           // temporary lower limit after failure
	recovery batchRecovery // nil during ordinary batching
}

// Either isolate fixes on a broken head or search a batch for the culprit.
// The run that triggered recovery belongs to that particular decision.
type batchRecovery interface {
	source(head string, work []Request) RunID
}

type brokenTarget struct {
	head string
	from RunID
}

func (t brokenTarget) source(head string, _ []Request) RunID {
	if head == t.head {
		return t.from
	}
	return ""
}

func (b batchPolicy) isolating(head string) bool {
	target, ok := b.recovery.(brokenTarget)
	return ok && target.head == head
}

type batchSearch struct {
	from     RunID
	size     int           // how much failed together when this search began
	suspects []string      // tips to bisect, in queue order
	cleared  []string      // failed with the suspects but can't be to blame
	failed   []EvidenceKey // inputs of the checks that failed together
	narrowed bool          // a quick check found the suspects
}

func (b batchPolicy) search() batchSearch {
	search, _ := b.recovery.(batchSearch)
	return search
}

func (s batchSearch) active() bool { return len(s.suspects)+len(s.cleared) > 0 }
func (s batchSearch) includes(sha string) bool {
	return slices.Contains(s.suspects, sha) || slices.Contains(s.cleared, sha)
}
func (s batchSearch) involves(work []Request) bool {
	return slices.ContainsFunc(work, func(q Request) bool { return s.includes(q.SHA) })
}
func (s batchSearch) source(_ string, work []Request) RunID {
	if s.involves(work) {
		return s.from
	}
	return ""
}

// Only the same input on a request from this search confirms an earlier failure.
func (s batchSearch) failuresFor(work []Request) []EvidenceKey {
	if len(s.failed) > 0 && s.involves(work) {
		return s.failed
	}
	return nil
}

func (b *batchPolicy) setSearch(s batchSearch) {
	if s.active() {
		b.recovery = s
	} else {
		b.recovery = nil
	}
}

func (b *batchPolicy) remove(drop func(string) bool) {
	s, ok := b.recovery.(batchSearch)
	if !ok {
		return
	}
	s.suspects = slices.DeleteFunc(s.suspects, drop)
	s.cleared = slices.DeleteFunc(s.cleared, drop)
	b.setSearch(s)
}

func (b *batchPolicy) retain(waiting []Request) {
	b.remove(func(sha string) bool { return !contains(waiting, sha) })
}

func (b *batchPolicy) unanswered(from RunID, work []Request) {
	s := batchSearch{from: from, size: min(len(work), b.most())}
	for _, q := range work {
		s.suspects = append(s.suspects, q.SHA)
	}
	b.setSearch(s)
}

// most is how much work to try together when nothing has failed that is still in line.
func (b batchPolicy) most() int {
	if b.limit == 0 {
		return b.maximum()
	}
	return min(b.limit, b.maximum())
}

func (b batchPolicy) maximum() int {
	switch {
	case b.ceiling < 0:
		return math.MaxInt
	case b.ceiling == 0:
		return DefaultBatch
	default:
		return b.ceiling
	}
}

// choose leaves the full queue available for conflict checks. below is what each piece of
// work builds on, by commit. A stack isn't cut at the limit if the rest of it comes next.
func (b batchPolicy) choose(head string, waiting []Request, below map[string][]Request) []Request {
	only := func(tips []string) []Request {
		work := slices.DeleteFunc(slices.Clone(waiting), func(q Request) bool { return !slices.Contains(tips, q.SHA) })
		if len(work) == 0 || len(below[work[0].SHA]) == 0 {
			return work
		}
		// A parent may have joined the queue since the failure. Trying
		// the child alone would merge nothing and immediately retry it.
		// Start with a parent that can land on its own, in queue order.
		for _, q := range waiting {
			if len(below[q.SHA]) == 0 && contains(below[work[0].SHA], q.SHA) {
				return []Request{q}
			}
		}
		return nil
	}
	search := b.search()
	switch {
	case b.isolating(head):
		return slices.Clone(waiting[:min(len(waiting), 1)])
	case len(search.cleared) > 0:
		return only(search.cleared) // it doesn't have to wait for the search
	case len(search.suspects) > 0:
		return only(search.suspects[:max(1, len(search.suspects)/2)])
	}
	n := min(len(waiting), b.most())
	for n < min(len(waiting), b.maximum()) && slices.ContainsFunc(below[waiting[n].SHA], func(p Request) bool { return contains(waiting[:n], p.SHA) }) {
		n++
	}
	return slices.Clone(waiting[:n])
}

// source returns the run that failed and has this work tried by itself now, if one did.
func (b batchPolicy) source(head string, work []Request) RunID {
	if b.recovery == nil {
		return ""
	}
	return b.recovery.source(head, work)
}

func (b *batchPolicy) accept(work []Request) {
	b.remove(func(sha string) bool { return contains(work, sha) })
	if !b.search().active() && b.limit != 0 {
		b.limit += min(b.limit, b.maximum()-b.limit)
	}
}

type failureDecision uint8

const (
	splitFirst failureDecision = iota
	investigateEnvironment
	confirmThenInvestigate
)

// afterFailure decides what to investigate once we know which checks also
// failed without the work. Split a failing batch before blaming the environment
// unless the branch itself failed. A lone failure is confirmed already if the same checks
// failed for a batch, on the same files.
func (b batchPolicy) afterFailure(a *attempt, twice bool) failureDecision {
	if len(a.before) > 0 {
		return investigateEnvironment
	}
	if len(a.work) != 1 {
		return splitFirst
	}
	previous := b.search().failuresFor(a.work)
	again := len(a.failed) > 0 && !slices.ContainsFunc(a.failed, func(c plannedCheck) bool { return !slices.Contains(previous, c.key) })
	if twice || again {
		return investigateEnvironment
	}
	return confirmThenInvestigate
}

type landingAction uint8

const (
	rejectSingle landingAction = iota
	isolateFixes
	splitBatch
)

// shrink limits the next ordinary batch after a confirmed failure.
func (b *batchPolicy) shrink(size int) {
	b.limit = min(b.most(), max(2, size/2))
}

// afterFailedLanding plans the next batch without changing the live policy.
// The caller can still fail to record a rejection and must then keep the
// previous policy.
func (b batchPolicy) afterFailedLanding(a *attempt) (batchPolicy, landingAction) {
	previous := b.search()
	size := b.most()
	narrowed := false
	if previous.involves(a.work) {
		size, narrowed = previous.size, previous.narrowed
	} else if len(a.work) > 1 {
		size = min(len(a.work), size)
	}
	if len(a.work) == 1 {
		if !b.isolating(a.head) {
			b.recovery = nil
		}
		if len(a.before) == 0 && !narrowed {
			// Halve the size of the original batch, even after several splits.
			b.shrink(size)
		}
		return b, rejectSingle
	}
	// If all failures were already present, batching can hide a fix.
	if len(a.before) > 0 && len(a.before) == len(a.failed) {
		b.recovery = brokenTarget{head: a.head, from: a.run.ID}
		return b, isolateFixes
	}
	// Bisect only the suspects after landing the cleared work.
	next := batchSearch{from: a.run.ID, size: size, narrowed: a.narrowed}
	for _, c := range a.failed {
		next.failed = append(next.failed, c.key)
	}

	for _, q := range a.work {
		if contains(a.unsure, q.SHA) {
			continue
		}
		if len(a.suspects) == 0 || contains(a.suspects, q.SHA) {
			next.suspects = append(next.suspects, q.SHA)
		} else {
			next.cleared = append(next.cleared, q.SHA)
		}
	}
	b.setSearch(next)
	return b, splitBatch
}
