package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type PushMode int

const (
	// WithLease requires the ref to hold the expected ID, or to be absent if it is empty.
	WithLease PushMode = iota
	FastForward
	Force
)

// RefUpdate describes one remote ref change. Only a leased update can
// specify the expected object. The zero mode requires an absent ref.
type RefUpdate struct {
	Ref  Ref
	next string
	mode PushMode
	old  string
}

// Update changes a ref only if it still holds old. Empty old means the ref
// must be absent. Empty next removes the ref.
func Update(ref Ref, old, next string) RefUpdate {
	return RefUpdate{Ref: ref, next: next, old: old}
}

func Delete(ref Ref, old string) RefUpdate { return Update(ref, old, "") }

// Advance leaves the ancestry check to Git on push.
func Advance(ref Ref, next string) RefUpdate {
	return RefUpdate{Ref: ref, next: next, mode: FastForward}
}

// Overwrite also mirrors deletions when next is empty.
func Overwrite(ref Ref, next string) RefUpdate {
	return RefUpdate{Ref: ref, next: next, mode: Force}
}

func (u RefUpdate) Target() string { return u.next }

func (u RefUpdate) Mode() PushMode { return u.mode }

func (u RefUpdate) Expects(id string) bool {
	return u.mode == WithLease && u.old == id
}

// Transaction applies all updates together. Build both the remote push and
// the local update from the same expected and replacement object IDs.
type Transaction []RefUpdate

// ErrStaleLease means a remote ref no longer holds the expected object.
var ErrStaleLease = errors.New("stale push lease")

// Push publishes a transaction atomically. Never invoke Git without a
// refspec: that would let push.default choose what to publish.
func (r Repository) Push(ctx context.Context, remote string, tx Transaction) error {
	if len(tx) == 0 {
		return errors.New("cannot push an empty ref transaction")
	}
	for _, u := range tx {
		if u.Ref == "" || u.mode == FastForward && u.next == "" {
			return errors.New("invalid ref update")
		}
	}
	_, err := r.Remote(ctx, tx.pushArgs(remote)...)
	if err != nil && strings.Contains(err.Error(), "stale info") {
		return fmt.Errorf("%w: %w", ErrStaleLease, err)
	}
	return err
}

func (tx Transaction) pushArgs(remote string) []string {
	args := []string{"push", "--quiet", "--no-verify"}
	if len(tx) > 1 {
		args = append(args, "--atomic")
	}
	return tx.refspecs(args, remote)
}

func (tx Transaction) refspecs(args []string, remote string) []string {
	for _, u := range tx {
		if u.mode == WithLease {
			args = append(args, "--force-with-lease="+u.Ref.String()+":"+u.old)
		}
	}
	args = append(args, remote)
	for _, u := range tx {
		spec := u.next + ":" + u.Ref.String()
		if u.mode == Force {
			spec = "+" + spec
		}
		args = append(args, spec)
	}
	return args
}

// Deletion reports one answer to a best-effort push. A changed lease
// leaves Deleted false and Refused empty so the next fetch can resolve it.
type Deletion struct {
	Ref     Ref
	Deleted bool
	Refused string
}

// DeleteRefs attempts leased deletions independently. Return the results
// even if Git exits unsuccessfully because another deletion failed.
func (r Repository) DeleteRefs(ctx context.Context, remote string, deletes []RefUpdate) ([]Deletion, error) {
	if len(deletes) == 0 {
		return nil, nil
	}
	for _, u := range deletes {
		if u.Ref == "" || u.mode != WithLease || u.old == "" || u.next != "" {
			return nil, errors.New("expected a leased deletion")
		}
	}
	args := Transaction(deletes).refspecs([]string{"push", "--porcelain", "--no-verify"}, remote)
	out, err := r.Remote(ctx, args...)
	var results []Deletion
	for line := range strings.Lines(out) {
		fields := strings.SplitN(strings.TrimSuffix(line, "\n"), "\t", 3)
		if len(fields) != 3 || !strings.HasPrefix(fields[1], ":") {
			continue
		}
		d := Deletion{Ref: Ref(fields[1][1:]), Deleted: fields[0] == "-"}
		if strings.HasPrefix(fields[2], "[remote rejected]") {
			d.Refused = fields[2]
		}
		results = append(results, d)
	}
	return results, err
}

// UpdateRefInput applies lease checks locally. Git only checks fast-forwards
// on push, so callers must mirror the accepted value after a successful push.
func (tx Transaction) UpdateRefInput() string {
	var input strings.Builder
	for _, u := range tx {
		switch {
		case u.next == "" && u.mode == Force:
			fmt.Fprintf(&input, "delete %s\n", u.Ref)
		case u.next == "" && u.old != "":
			fmt.Fprintf(&input, "delete %s %s\n", u.Ref, u.old)
		case u.next == "":
			fmt.Fprintf(&input, "verify %s\n", u.Ref)
		case u.mode != WithLease:
			fmt.Fprintf(&input, "update %s %s\n", u.Ref, u.next)
		case u.old == "":
			fmt.Fprintf(&input, "create %s %s\n", u.Ref, u.next)
		default:
			fmt.Fprintf(&input, "update %s %s %s\n", u.Ref, u.next, u.old)
		}
	}
	return input.String()
}
