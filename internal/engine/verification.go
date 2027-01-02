package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// onMainline checks where the watched branch has been. An ordinary
// ancestor check would also admit the tips of merged side branches.
func (r Repo) onMainline(head, commit string) (bool, error) {
	if commit == head {
		return true, nil
	}
	if n, ok := r.snapshotPast.distance(commit, head); ok && commit != "" {
		return n >= 0, nil
	}
	if _, parents, ok := r.looseLinks(head); ok && len(parents) > 0 && parents[0] == commit && r.plainHistory() {
		return true, nil
	}
	line, err := r.mainline(head)
	return slices.Contains(line, commit), err
}

// Confidence tags are shared by stage name. A different branch may have
// moved one, or the watched branch may have been rewritten.
func (r Repo) confidenceConflict(head, tag, commit string) (string, error) {
	if commit == "" {
		return "", nil
	}
	if on, err := r.onMainline(head, commit); err != nil || on {
		return "", err
	}
	return fmt.Sprintf("%s points to %s outside the first-parent history of %s", tag, short(commit), short(head)), nil
}

// One append-only history per stage. Each subject is the exact commit the
// confidence tag used to point to. The current tag remains authoritative,
// including on upgrade from a watcher that wrote no history.

func (r Repo) previousPasses(stage string) (map[string]bool, error) {
	tip, err := r.ref(protocol.Passes + stage)
	if err != nil || tip == "" {
		return nil, err
	}
	out, err := r.git("log", "--first-parent", "--format=%s", tip)
	if err != nil {
		return nil, err
	}
	past := map[string]bool{}
	for id := range strings.SplitSeq(out, "\n") {
		if !isID(id) {
			return nil, fmt.Errorf("invalid pass in %s history: %q", stage, id)
		}
		past[id] = true
	}
	return past, nil
}

// advanceConfidence archives the displaced tag in the same transaction.
// A competing verifier must retry against both new refs.
func (r Repo) advanceConfidence(ctx context.Context, stage Stage, target, old string, shared bool) error {
	tag := git.Tag(stage.Tag())
	history := protocol.Passes + stage.Name
	tx := git.Transaction{git.Update(tag, old, target)}
	if old != "" {
		previous, err := r.commit(old)
		if err != nil {
			return err
		}
		tip, err := r.ref(history)
		if err != nil {
			return err
		}
		next, err := r.addPass(ctx, previous, tip)
		if err != nil {
			return err
		}
		tx = append(tx, git.Update(git.Ref(history), tip, next))
	}
	return r.publishVerification(ctx, tx, shared)
}

// The first update is the authoritative ref for this verification.
func (r Repo) publishVerification(ctx context.Context, tx git.Transaction, shared bool) error {
	if shared {
		if err := r.commands().Push(ctx, remoteName, tx); err != nil {
			return err
		}
	}
	defer r.lockRefs()()
	if shared {
		// A fetch may have installed this update or a newer one during the push.
		raw, err := r.ref(tx[0].Ref.String())
		if err != nil || !tx[0].Expects(raw) {
			return err
		}
	}
	// Let Git finish the local transaction even when a watcher stops mid-update.
	_, err := r.commands().Input(context.Background(), tx.UpdateRefInput(), "update-ref", "--stdin")
	return err
}

type stagePasses struct {
	stage  string
	latest string
	past   map[string]bool
}

func (r Repo) stagePasses(stage Stage) (stagePasses, error) {
	_, latest, err := r.tag(stage.Tag())
	if err != nil {
		return stagePasses{}, err
	}
	past, err := r.previousPasses(stage.Name)
	return stagePasses{stage.Name, latest, past}, err
}

func (v stagePasses) verified(commit string) bool {
	return commit != "" && (commit == v.latest || v.past[commit])
}

func (r Repo) addPass(ctx context.Context, commit, tip string) (string, error) {
	var parents []string
	if tip != "" {
		parents = append(parents, tip)
	}
	return r.reportCommit(ctx, commit, "", parents...)
}

// A rollback can pass for the first time after a newer release. Append it
// directly to history so the confidence tag never needs to move backwards.
func (r Repo) recordRollback(ctx context.Context, stage Stage, commit string, shared bool) error {
	ref := protocol.Passes + stage.Name
	tip, err := r.ref(ref)
	if err != nil {
		return err
	}
	next, err := r.addPass(ctx, commit, tip)
	if err != nil {
		return err
	}
	tx := git.Transaction{git.Update(git.Ref(ref), tip, next)}
	return r.publishVerification(ctx, tx, shared)
}
