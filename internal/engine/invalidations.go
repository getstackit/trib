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
// return distinguishes previously published failures from ones still needing migration.
func evidenceReport(repo Repo, stage string, events *recorder) (Report, []Disproof, error) {
	last, err := repo.report(stage)
	if err != nil {
		return last, nil, err
	}
	var data json.RawMessage
	if err := events.readClaimed(repo, protocol.Disproved+stage, &data); err != nil {
		return last, nil, err
	}
	if data == nil {
		return last, nil, nil
	}
	var saved invalidations
	if err := json.Unmarshal(data, &saved); err != nil {
		return last, nil, err
	}
	if saved.Disproved == nil {
		return last, nil, fmt.Errorf("missing disproofs for %s", stage)
	}
	last.Disproved = disproving(saved.Disproved, last.Disproved)
	return last, saved.Disproved, nil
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
		// Replace the last observed set while retaining unpublished failures.
		local := slices.DeleteFunc(slices.Clone(r.report.Disproved), knownFailures(r.observed))
		r.report.Disproved = disproving(local, saved.Disproved)
		r.observed = saved.Disproved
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
	if r.migrate {
		// A failure seen only in legacy progress is an addition, even
		// when another stage report is already in the log.
		known := knownFailures(r.observed)
		before = slices.DeleteFunc(slices.Clone(before), func(d Disproof) bool { return !known(d) })
		r.migrate = false
	}
	events := changing(nil, invalidationName(r.stage), data)
	events[0].prior = &invalidations{Disproved: before}
	return events
}

// Match the exact occurrence, including its timestamp. JSON strips the
// monotonic clock and can change the time zone.
func knownFailures(all []Disproof) func(Disproof) bool {
	seen := make(map[Disproof]bool, len(all))
	for _, d := range all {
		d.Time = d.Time.UTC()
		seen[d] = true
	}
	return func(d Disproof) bool {
		d.Time = d.Time.UTC()
		return seen[d]
	}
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
	// Drop unchanged entries retired by a competing pass. Preserve
	// outstanding failures that this writer never saw.
	prior, currentFailure := knownFailures(e.prior.Disproved), knownFailures(saved.Disproved)
	next.Disproved = slices.DeleteFunc(next.Disproved, func(d Disproof) bool {
		return prior(d) && !currentFailure(d)
	})
	unseen := slices.DeleteFunc(saved.Disproved, prior)
	next.Disproved = disproving(next.Disproved, unseen)
	e.now, err = json.Marshal(next)
	return err
}

// A restart also reads live progress for compatibility with older writers.
// Use the reconciled failures there, including on a heartbeat that has no
// invalidation event of its own. A pending invalidation may follow progress.
func (s state) alignDisproofs(name string, report any, following []Event) error {
	stage, live := strings.CutPrefix(name, "live/")
	progress, ok := report.(map[string]any)
	if !live || !ok || progress["disproved"] == nil {
		return nil
	}
	ref := invalidationName(stage)
	var data []byte
	for _, e := range following {
		if e.about == ref {
			data = e.now
			break
		}
	}
	if data == nil {
		if s[ref] == nil {
			return nil
		}
		// Log replay edits nested objects in place. Give progress its own copy.
		var err error
		data, err = json.Marshal(s[ref])
		if err != nil {
			return err
		}
	}
	var saved struct{ Disproved []any }
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	if saved.Disproved == nil {
		return fmt.Errorf("missing disproofs for %s", stage)
	}
	if len(saved.Disproved) == 0 {
		delete(progress, "disproved")
	} else {
		progress["disproved"] = saved.Disproved
	}
	return nil
}
