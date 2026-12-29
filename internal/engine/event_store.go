package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// eventsSince returns what the commits that lead to one have, oldest first. It leaves out
// those that lead to an earlier one, unless that is empty.
func (r Repo) eventsSince(from, to string) (events []Event, err error) {
	// Mostly there are only a few new ones, and trib can read those without git.
	var datas []string
	at := to
	for range 20 {
		_, commit, ok := r.object(at)
		if !ok {
			break
		}
		data, err := r.git("cat-file", "blob", at+":"+reportFile)
		if err != nil {
			return nil, err
		}
		datas = append(datas, data)
		at = ""
		for line := range strings.Lines(string(commit)) {
			if line == "\n" {
				break
			}
			if parent, ok := strings.CutPrefix(line, "parent "); ok {
				at = strings.TrimSpace(parent)
			}
		}
		if at == from || at == "" {
			slices.Reverse(datas)
			return parseEvents(datas)
		}
	}
	args := []string{"rev-list", "--reverse", to}
	if from != "" {
		args = append(args, "^"+from)
	}
	list, err := r.git(args...)
	if err != nil {
		return nil, err
	}
	datas, err = r.reportBlobs(strings.Fields(list))
	if err != nil {
		return nil, err
	}
	return parseEvents(datas)
}

// reportBlobs reads the reports in the same order as their commits.
func (r Repo) reportBlobs(commits []string) ([]string, error) {
	ids := make([]string, len(commits))
	for i, commit := range commits {
		ids[i] = commit + ":" + reportFile
	}
	return r.commands().Blobs(context.Background(), ids)
}

// Decode each commit separately so a broken batch still fails the entire
// read. Join the batches once, avoiding repeated copies of the full history.
func parseEvents(datas []string) ([]Event, error) {
	batches := make([][]Event, 0, len(datas))
	for _, data := range datas {
		var some []Event
		if err := json.Unmarshal([]byte(data), &some); err != nil {
			return nil, fmt.Errorf("reading events: %w", err)
		}
		if len(some) > 0 {
			batches = append(batches, some)
		}
	}
	if len(batches) == 1 {
		return batches[0], nil
	}
	return slices.Concat(batches...), nil
}

func (r Repo) fetchEvents(ctx context.Context, ref string) error {
	defer r.lockRefs()()
	_, err := r.commands().Remote(ctx, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", remoteName, "+"+ref+":"+ref)
	return err
}

// localMirrors maps a successful publication to the refs a fetch would
// update. Request markers are reconciled by the next fetch, as a client
// may already have replaced one.
func localMirrors(tx git.Transaction) git.Transaction {
	var local git.Transaction
	for _, u := range tx {
		if strings.HasPrefix(u.Ref.String(), protocol.Requests) || strings.HasPrefix(u.Ref.String(), "refs/heads/"+protocol.RequestBranches) {
			continue
		}
		mirror := func(ref string) { local = append(local, git.Overwrite(git.Ref(ref), u.Target())) }
		if branch, ok := u.Ref.BranchName(); ok {
			mirror(protocol.Branches + branch)
			if !isHotfixBranch(branch) {
				mirror(remoteBranchRef(branch))
			}
		} else {
			mirror(u.Ref.String())
		}
	}
	return local
}

// updateRefs does what git update-ref --stdin takes.
func (r Repo) updateRefs(updates string) error {
	defer r.lockRefs()()
	_, err := r.commands().Input(context.Background(), updates, "update-ref", "--stdin")
	return err
}
