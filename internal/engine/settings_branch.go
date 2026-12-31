package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/getstackit/trib/internal/git"
)

type branchChange struct {
	old, title string
	value      any
}

// changeSetting retries the entire edit against the latest branch on a lost
// lease. Returning nil from edit leaves the branch alone.
func (t *Trib) changeSetting(ctx context.Context, target, action, name, trailer string, edit func(Worker) (*branchChange, error)) error {
	for try := 1; ; try++ {
		ref, shared, err := t.sync(ctx, target)
		if err != nil {
			return err
		}
		if !shared {
			return fmt.Errorf("%s needs a remote named %s", action, remoteName)
		}
		w, err := t.repo.readWorker(target)
		if err != nil {
			return err
		}
		change, err := edit(w)
		if err != nil || change == nil {
			return err
		}
		data, err := json.Marshal(change.value)
		if err != nil {
			return err
		}
		head, err := t.repo.commit(ref)
		if err != nil {
			return err
		}
		id, err := t.repo.emptyCommit(ctx, head, t.by.message(change.title+"\n\n"+trailer+": "+string(data)+"\n"))
		if err != nil {
			return err
		}
		err = t.repo.commands().Push(ctx, remoteName, git.Transaction{git.Update(git.Branch(name), change.old, id)})
		if try == 3 || !errors.Is(err, git.ErrStaleLease) {
			return err
		}
		fmt.Fprintln(t.out, "somebody else changed that in the meantime, trying again")
	}
}
