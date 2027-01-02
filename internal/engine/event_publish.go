package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"miren.dev/proof/constrain"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/held"
	"github.com/getstackit/trib/internal/protocol"
)

type reportLease struct{ old, next string }

// A publication updates the log, its reports and any accompanying refs in
// one atomic push. Only apply it locally once we know the push succeeded.
type publication struct {
	tx    git.Transaction
	tip   string
	batch []Event
	now   state
}

// sentEvents tracks a push that may be on the remote but was not applied locally.
type sentEvents struct {
	old, tip      string
	once          []int64
	last, receipt int64
}

const maxEventRetries = 5

// add writes events down after all that others wrote, and shares the reports that they
// change.
func (l *eventLog) add(ctx context.Context, events []Event, with git.Transaction) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	reports := map[string]string{} // the commit that holds each one, by ref
	for try := 0; ; try++ {
		if err := l.catchUp(); err != nil {
			return err
		}
		if err := l.settleAttempts(); err != nil {
			return err
		}
		mine, err := l.allowed(events)
		if err != nil {
			return err
		}
		if len(l.written) > 0 {
			mine = slices.DeleteFunc(slices.Clone(mine), func(e Event) bool { return l.written[e.once] })
		}
		p, err := l.preparePublication(ctx, mine, with, reports)
		if err != nil {
			return err
		}
		if len(p.tx) == 0 {
			l.written = nil
			return l.remember(events)
		}
		if pushErr := l.pushPublication(ctx, p.tx, len(with) > 0); pushErr != nil {
			retry, err := l.recoverPublication(ctx, p.tip, try, pushErr)
			if err != nil || retry {
				l.attempted(p, mine)
			}
			if err != nil {
				return err
			}
			if retry {
				continue
			}
		}
		if err := l.applyPublication(p); err != nil {
			// flush requeues the batch even though the remote accepted it.
			l.attempted(p, mine)
			return err
		}
		l.written = nil
		return l.remember(events)
	}
}

// attempted keeps the event IDs until catchUp can see the outcome.
func (l *eventLog) attempted(p *publication, events []Event) {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	held.Must(&l.mu)
	if len(p.batch) == 0 {
		return
	}
	last := p.batch[len(p.batch)-1]
	a := sentEvents{old: l.tip, tip: p.tip, last: last.N, receipt: last.Receipts[l.sender]}
	for _, e := range events {
		if e.once != 0 {
			a.once = append(a.once, e.once)
		}
	}
	if len(a.once) > 0 {
		l.unsure = append(l.unsure, a)
	}
}

// settleAttempts finds out which of those got there after all, once the log has moved on.
// Until then they still can. What they brought stays in written until nobody has it to
// write down any more.
func (l *eventLog) settleAttempts() error {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	held.Must(&l.mu)
	var checkErr error
	l.unsure = slices.DeleteFunc(l.unsure, func(a sentEvents) bool {
		if checkErr != nil || l.tip == a.old || l.tip == "" {
			return false
		}
		// After compaction even an accepted push is no longer an ancestor.
		// Only one proposal against a given parent can have won its lease.
		there := a.receipt != 0 && l.receipts[l.sender] == a.receipt
		if a.receipt == 0 || l.cut < a.last {
			var err error
			there, err = l.repo.contains(l.tip, a.tip)
			if err != nil {
				checkErr = err
				return false // retry the ancestry check before sending anything
			}
		}
		if there {
			if l.written == nil {
				l.written = map[int64]bool{}
			}
			for _, id := range a.once {
				l.written[id] = true
			}
		}
		return true
	})
	return checkErr
}

// A competing writer changes the log parent and event numbers. The report
// commits can be reused unless they carry disproofs reconciled against that parent.
func (l *eventLog) preparePublication(ctx context.Context, events []Event, with git.Transaction, reports map[string]string) (*publication, error) {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	batch, now, err := l.batch(events)
	if err != nil {
		return nil, err
	}
	pack := objectBatch{repo: l.repo}
	tx := slices.Clone(with)
	tip := l.tip
	if len(batch) > 0 {
		before := []string{tip}
		if l.since+len(batch) > 2*keepEvents {
			batch, before = l.shorten(batch, now), nil
		} else if tip == "" {
			before = nil
		}
		if l.sender != "" {
			// A fresh number per proposal distinguishes a rejected batch
			// from a later one with additional pending events.
			last := &batch[len(batch)-1]
			if last.Receipts == nil {
				last.Receipts = make(map[string]int64)
			}
			last.Receipts[l.sender] = recorded.Add(1)
		}
		data, err := json.Marshal(batch)
		if err != nil {
			return nil, err
		}
		tip = pack.commit(progressSubject, string(data), before...)
		// It only gets there if nobody else wrote something in the meantime.
		tx = append(tx, git.Update(git.Ref(l.ref), l.tip, tip))
	}
	changed := map[string]bool{}
	for _, e := range batch {
		for name := range e.Changes {
			changed[name] = true
		}
	}
	for _, e := range events {
		// Check ownership again after every competing push.
		if e.claims != "" && e.now != nil && !l.takenOver(e.claims) {
			ref := protocol.Root + e.claims
			if reports[ref] == "" {
				reports[ref] = pack.commit(progressSubject, string(e.now))
			}
			tx = append(tx, git.Overwrite(git.Ref(ref), reports[ref]))
		}
		if e.about == "" || e.lease == nil && l.writer != nil && !changed[e.about] {
			continue // or the ref says that already, and a newer one may have changed it since
		}
		ref := protocol.Root + e.about
		if reports[ref] == "" || e.prior != nil || strings.HasPrefix(ref, protocol.Live) {
			data, err := json.Marshal(now[e.about])
			if err != nil {
				return nil, err
			}
			reports[ref] = pack.commit(progressSubject, string(data))
		}
		if e.lease != nil {
			e.lease.next = reports[ref]
			tx = append(tx, git.Update(git.Ref(ref), e.lease.old, e.lease.next))
		} else {
			tx = append(tx, git.Overwrite(git.Ref(ref), reports[ref]))
		}
	}
	if err := pack.store(ctx); err != nil {
		return nil, err
	}
	return &publication{tx: tx, tip: tip, batch: batch, now: now}, nil
}

func (l *eventLog) pushPublication(ctx context.Context, tx git.Transaction, lockRefs bool) error {
	if lockRefs {
		// Git also updates remote-tracking branches. Release the lock before
		// recovery, since fetching the log takes the same lock.
		defer l.repo.lockRefs()()
	}
	return l.repo.commands().Push(ctx, remoteName, tx)
}

func (l *eventLog) recoverPublication(ctx context.Context, tip string, try int, pushErr error) (retry bool, err error) {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	if err := l.repo.fetchEvents(ctx, l.ref); err != nil {
		return false, pushErr
	}
	remote, err := l.repo.ref(l.ref)
	if err != nil {
		return false, err
	}
	return publicationResult(l.tip, tip, remote, try, pushErr)
}

// An unchanged log cannot confirm a push, even if we only sent reports.
func publicationResult(old, tip, remote string, try int, pushErr error) (retry bool, err error) {
	switch {
	case remote == old:
		return false, pushErr
	case remote == tip:
		return false, nil // Only the reply was lost.
	case try >= maxEventRetries:
		return false, pushErr
	default:
		return true, nil // Another writer advanced the log.
	}
}

func (l *eventLog) applyPublication(p *publication) error {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	batch := p.batch
	// The next fetch would do this too, but this way it has nothing to bring.
	if err := l.repo.updateRefs(localMirrors(p.tx).UpdateRefInput()); err != nil {
		return err
	}
	if len(batch) > 0 {
		if batch[len(batch)-1].Known != nil {
			l.eventHistory = newEventHistory() // the snapshot replaces the old root
		}
		for _, e := range batch {
			l.observeEvent(e)
		}
		l.appendVisible(batch)
		l.tip, l.last = p.tip, batch[len(batch)-1].N
		l.since += len(batch)
	}
	l.state = p.now
	return nil
}
