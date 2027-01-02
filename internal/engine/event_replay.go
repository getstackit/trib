package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"

	"miren.dev/proof/constrain"
)

// keepEvents is how many are kept at least. Once there are twice as many, the older
// half goes.
const keepEvents = 5000

// eventHistory holds the reports and visible events reconstructed from the log.
// The owning eventLog guards it with mu.
type eventHistory struct {
	events   []Event // oldest first, without the ones that aren't shown and without changes
	last     int64   // the number of the newest one, shown or not
	since    int     // how many there are, shown or not, since the log was cut short
	state    state
	heard    map[string]heard  // who speaks for the reports
	known    *knownWork        // what they say about the refs
	cut      int64             // newest snapshot number
	receipts map[string]int64  // receipts from older recorders
	metadata map[string]string // private reports carried through older snapshots
}

func newEventHistory() eventHistory {
	return eventHistory{state: state{}, heard: map[string]heard{}, known: newKnownWork()}
}

// state has what the reports say after some events, by what Changes calls them.
type state map[string]any

func (s state) take(e Event) error {
	for name, changes := range e.Changes {
		if privateReport(name) {
			continue
		}
		for _, change := range changes {
			now, err := change.make(s[name])
			if err != nil {
				return fmt.Errorf("event %d, %s: %w", e.N, name, err)
			}
			s[name] = now
		}
	}
	return nil
}

func (l *eventHistory) take(added []Event) error {
	// A new root can start entirely beyond the last event we saw.
	// The snapshot follows its retained prefix in the same commit.
	if l.last > 0 && slices.ContainsFunc(added, func(e Event) bool { return e.Known != nil }) {
		*l = newEventHistory()
	}
	visible := added
	for i, e := range added {
		if e.N <= l.last {
			// The log was cut short, and starts again with what was here already.
			*l = newEventHistory()
			visible = added[i:]
		}
		if err := l.state.take(e); err != nil {
			return err
		}
		l.observeEvent(e)
		l.last = e.N
		l.since++
	}
	l.appendVisible(visible)
	if len(l.events) > 2*keepEvents {
		l.events = slices.Clone(l.events[len(l.events)-keepEvents:])
	}
	return nil
}

func (l *eventHistory) observeEvent(e Event) {
	l.readMetadata(e)
	l.hear(e)
	l.known.take(e)
	if e.Known != nil {
		l.cut = e.N
		l.receipts = maps.Clone(e.Receipts)
	} else if len(e.Receipts) != 0 {
		if l.receipts == nil {
			l.receipts = make(map[string]int64)
		}
		maps.Copy(l.receipts, e.Receipts)
	}
}

// Both replay and a successful publication can start a history with thousands
// of events. Allocate the visible ones together without keeping the reports.
func (l *eventHistory) appendVisible(batch []Event) {
	if len(batch) > cap(l.events)-len(l.events) {
		visible := 0
		for i := range batch {
			if batch[i].Kind != Noted {
				visible++
			}
		}
		l.events = slices.Grow(l.events, visible)
	}
	for _, e := range batch {
		if e.Kind != Noted {
			l.events = append(l.events, e.plain())
		}
	}
}

// plain leaves out what an event changes in the reports.
func (e Event) plain() Event {
	e.Receipts = nil
	e.lease = nil
	e.prior = nil
	e.Changes, e.Writers, e.Known, e.about, e.now, e.part, e.once = nil, nil, nil, "", nil, "", 0
	return e
}

// batch numbers events and works out what they change, and has the reports as they are
// after that. It leaves out what changes nothing.
func (l *eventLog) batch(events []Event) (batch []Event, now state, err error) {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	now = maps.Clone(l.state)
	by := cloneHeard(l.heard)
	for i, e := range events {
		if e.about != "" {
			var report any
			if err := json.Unmarshal(e.now, &report); err != nil {
				return nil, nil, err
			}
			if l.writer != nil {
				if err := now.alignDisproofs(e.about, report, events[i+1:]); err != nil {
					return nil, nil, err
				}
			}
			if changes := edits(now[e.about], report); len(changes) > 0 {
				e.Changes = map[string][]edit{e.about: changes}
				l.speaks(&e, e.about, by)
			}
			now[e.about] = report
		}
		if e.claims != "" && !l.takenOver(e.claims) {
			l.speaks(&e, e.claims, by)
		}
		if e.Kind == Noted && len(e.Changes) == 0 && len(e.Writers) == 0 {
			continue
		}
		e.N = l.last + 1 + int64(len(batch))
		e.identify(batch, l.events)
		if batch == nil {
			batch = make([]Event, 0, len(events))
		}
		batch = append(batch, e)
	}
	return batch, now, nil
}

// shorten returns what the log starts again with: the last events, and then all that the
// reports say, and what the events that are gone did about the refs. Without that, the next
// trib watch would take what it finds there for news.
func (l *eventLog) shorten(batch []Event, now state) (kept []Event) {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	// Fill from the end so the already plain history can be copied in order.
	start := min(keepEvents, len(l.events)+len(batch))
	kept = make([]Event, start, start+1)
	for i := len(batch) - 1; i >= 0 && start > 0; i-- {
		if batch[i].Kind != Noted {
			start--
			kept[start] = batch[i].plain()
		}
	}
	n := min(start, len(l.events))
	start -= n
	kept = kept[start:]
	copy(kept, l.events[len(l.events)-n:])
	last := batch[len(batch)-1]
	all := Event{N: last.N + 1, Time: last.Time, Kind: Noted, Changes: map[string][]edit{}, Known: l.known.clone(), Receipts: maps.Clone(l.receipts)}
	owners := eventHistory{heard: cloneHeard(l.heard)}
	for _, e := range batch {
		all.Known.take(e)
		owners.hear(e)
	}
	all.Writers = owners.writers()
	l.keepMetadata(&all)
	for name, report := range now {
		all.Changes[name] = []edit{{To: report}}
	}
	return append(kept, all)
}

// identify runs after numbering, including after a competing publisher moved
// the log. A tag can arrive after the stage has started on another commit.
func (e *Event) identify(batch, history []Event) {
	switch e.Kind {
	case BranchesDeleted, RunStarted, WorkReleased:
		e.Automatic = true
	case StageChecking:
		e.StageAttempt = e.N
	case StageFailed, StagePassed, StageStuck, StageUnstuck, CheckStarted, CheckPassed, CheckFailed, CheckStopped, CheckInterrupted, CheckSkipped:
		e.Automatic = e.Kind == CheckStarted && e.Try > 1
		if e.Run != "" || e.Branch != "" || e.Commit == "" || e.Stage == "" {
			return
		}
		for _, events := range [][]Event{batch, history} {
			for i := len(events) - 1; i >= 0; i-- {
				prior := &events[i]
				if prior.Stage != e.Stage || prior.Commit != e.Commit {
					continue
				}
				if prior.StageAttempt != 0 {
					e.StageAttempt = prior.StageAttempt
					return
				}
				if prior.Kind == StageChecking {
					e.StageAttempt = prior.N
					return
				}
			}
		}
	}
}
