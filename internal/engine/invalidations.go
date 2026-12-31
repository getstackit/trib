package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"miren.dev/proof/constrain"

	"github.com/getstackit/trib/internal/protocol"
)

// Keep the outstanding disproofs in their own ref. An ordinary run can
// replace live progress, but only the watcher retires a disproof there.
type invalidations struct {
	Disproved []Disproof `json:"disproved"`
}

func invalidationName(stage string) string {
	return strings.TrimPrefix(protocol.Disproved, protocol.Root) + stage
}

// Acquire the stage before reading its invalidations. A retiring watcher
// cannot publish an older set after the new watcher has taken over.
func (t *Trib) openStage(ctx context.Context, stage string, shared bool) error {
	r := t.live
	if r == nil {
		return nil
	}
	r.mu.Lock()
	opened := r.stage != ""
	r.mu.Unlock()
	if opened {
		return nil
	}
	if shared {
		if err := r.events.claim(ctx, invalidationName(stage)); err != nil {
			return err
		}
	}
	r.open(t.repo, stage, shared)
	return nil
}

// Include disproofs from watchers that only wrote live reports, which b7e7d9ca was the last to do. The second
// return says whether the next publication should carry them forward.
func evidenceReport(repo Repo, stage string, events *recorder) (Report, bool, error) {
	last, err := repo.report(stage)
	if err != nil {
		return last, false, err
	}
	var data json.RawMessage
	if err := events.readClaimed(repo, protocol.Disproved+stage, &data); err != nil {
		return last, false, err
	}
	if data == nil {
		return last, len(last.Disproved) > 0, nil
	}
	var saved invalidations
	if err := json.Unmarshal(data, &saved); err != nil {
		return last, false, err
	}
	if saved.Disproved == nil {
		return last, false, fmt.Errorf("missing disproofs for %s", stage)
	}
	last.Disproved = disproving(saved.Disproved, last.Disproved)
	return last, !slices.Equal(last.Disproved, saved.Disproved), nil
}

// A surviving watcher can learn of another writer's disproof after
// opening the stage. Consult the log again only after such a replay.
// A failure discovered here is binding even if our local checks passed.
func (r *reporter) refreshDisproofs(repo Repo) {
	constrain.Holds(func() *sync.Mutex { return &r.mu })
	if r.unreadable || r.events == nil || r.events.log.writer == nil {
		return
	}
	version := r.events.log.replayed.Load()
	if version == r.replayed {
		return
	}
	var saved *invalidations
	if err := r.events.readClaimed(repo, protocol.Disproved+r.stage, &saved); err != nil || saved != nil && saved.Disproved == nil {
		r.unreadable = true
		return
	}
	if saved != nil {
		r.report.Disproved = disproving(r.report.Disproved, saved.Disproved)
	}
	r.replayed = version
}

// Publish in the same Git transaction as the stage report and event log.
func (r *reporter) invalidations(before []Disproof) []Event {
	constrain.Holds(func() *sync.Mutex { return &r.mu })
	if r.events.log.writer == nil || !r.migrate && slices.Equal(before, r.report.Disproved) {
		return nil
	}
	data, err := json.Marshal(invalidations{Disproved: append([]Disproof{}, r.report.Disproved...)})
	if err != nil {
		return nil
	}
	r.migrate = false
	events := changing(nil, invalidationName(r.stage), data)
	events[0].prior = &invalidations{Disproved: before}
	return events
}

// After quietAfter an older watcher may publish again. Its clean pass
// can retire only a disproof it saw. Reconcile against the leased log
// parent on every attempt, including a new failure for the same key.
func (e *Event) keepDisproofs(current any) error {
	if current == nil {
		return nil
	}
	data, err := json.Marshal(current)
	if err != nil {
		return err
	}
	var saved, next invalidations
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	if saved.Disproved == nil {
		return fmt.Errorf("missing disproofs for %s", e.about)
	}
	if err := json.Unmarshal(e.now, &next); err != nil {
		return err
	}
	unseen := slices.DeleteFunc(saved.Disproved, func(d Disproof) bool {
		return slices.ContainsFunc(e.prior.Disproved, func(old Disproof) bool {
			return old.Key == d.Key && old.Commit == d.Commit && old.Check == d.Check && old.Time.Equal(d.Time)
		})
	})
	if len(unseen) > 0 {
		next.Disproved = disproving(next.Disproved, unseen)
		e.now, err = json.Marshal(next)
	}
	return err
}
