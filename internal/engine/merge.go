package engine

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// A mergeConflict is a reason to hand work back. Other errors mean Git
// couldn't tell us whether it merges.
type mergeConflict struct {
	why   string
	files []string // empty if the histories have nothing in common
}

func (c mergeConflict) Error() string { return c.why }

func isMergeConflict(err error) bool {
	_, ok := errors.AsType[mergeConflict](err)
	return ok
}

// conflict is why work comes back that merge had this conflict with.
func (q Request) conflict(err error, restack string) Verdict {
	c, _ := errors.AsType[mergeConflict](err)
	return Verdict{Request: q.id(), Time: time.Now(), Why: c.why + restack, Reason: ReasonConflict, Files: c.files}
}

// merge computes a tree without touching any checkout.
func (r Repo) merge(head, work, branch string) (git.TreeID, error) {
	// When the work was based directly on head there is nothing to
	// reconcile. Keep both parents in the landing commit as usual.
	if isID(head) && isID(work) {
		if tree, parents, ok := r.looseLinks(work); ok && slices.Contains(parents, head) && r.plainHistory() {
			if kind, _, ok := r.object(head); ok && kind == "commit" {
				if kind, _, ok := r.object(tree); ok && kind == "tree" {
					return git.TreeID(tree), nil
				}
			}
		}
	}
	out, err := r.git("merge-tree", "--write-tree", "--name-only", "--no-messages", head, work)
	tree, err := readMergeTree(out, err)
	if files, ok := errors.AsType[conflictingFiles](err); ok {
		settled, trouble := r.settle(head, work, branch)
		if settled != "" {
			return git.TreeID(settled), nil
		}
		return "", mergeConflict{fmt.Sprintf("conflicts with %s at %s in %s%s", branch, short(head), files, trouble), files.paths()}
	}
	if err != nil {
		if _, none := r.git("merge-base", head, work); exitCode(none) == 1 {
			return "", mergeConflict{why: "it shares no history with " + branch}
		}
	}
	return tree, err
}

// conflictingFiles keeps Git's paths separate until a caller needs a message.
type conflictingFiles []string

func (files conflictingFiles) Error() string { return strings.Join(files, ", ") }

// paths takes off the quotes that Git puts around unusual names.
func (files conflictingFiles) paths() []string {
	paths := slices.Clone([]string(files))
	for i, file := range paths {
		if raw, err := strconv.Unquote(file); err == nil && strings.HasPrefix(file, `"`) {
			paths[i] = raw
		}
	}
	return paths
}

// readMergeTree reads a single --name-only --no-messages result. Missing
// objects can also give exit 1. Only a real merge produces a tree, and
// only a clean merge has a tree we can commit.
func readMergeTree(out string, err error) (git.TreeID, error) {
	// With -z Git terminates the tree ID and each raw path with NUL.
	// Otherwise Git quotes paths that contain newlines.
	separator := "\n"
	if strings.Contains(out, "\x00") {
		separator = "\x00"
	}
	tree, names, _ := strings.Cut(out, separator)
	names = strings.TrimRight(names, separator)
	if err != nil {
		if exitCode(err) == 1 && isID(tree) && names != "" {
			return "", conflictingFiles(strings.Split(names, separator))
		}
		return "", err
	}
	if !isID(tree) || names != "" {
		return "", errors.New("invalid tree from git merge-tree")
	}
	return git.TreeID(tree), nil
}

func exitCode(err error) int {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}
	return 0
}

// commitLanding makes the merge that lands some work. It has the work's author.
func (r Repo) commitLanding(tree git.TreeID, head git.CommitID, q Request, together int, trailers []string) (string, error) {
	return r.makeLanding(tree, head, q, trailers, protocol.Landing{
		Waited: max(0, time.Since(q.Time)).Round(time.Second), Together: together,
	})
}

func (r Repo) makeLanding(tree git.TreeID, head git.CommitID, q Request, trailers []string, landed protocol.Landing) (string, error) {
	var message strings.Builder
	// All versions so far take a merge's title from the first line of its body, see historyTitle.
	title := strings.Join(strings.Fields(q.Title), " ")
	if title == "" {
		title = "Land " + q.Branch
	}
	landed.Branch, landed.Request, landed.Scope = q.Branch, q.SHA, q.Scope
	fmt.Fprintf(&message, "%s\n\n%s\n\n%s\n", title, title, landed.Trailer())
	if q.reverts != "" {
		message.WriteString(revertTrailer + ": " + q.reverts + "\n")
	}
	for _, s := range q.restores {
		message.WriteString(backTrailer + ": " + s + "\n")
	}
	for _, s := range q.mends {
		message.WriteString(hotfixTrailer + ": " + s + "\n")
	}
	if len(q.skipped) > 0 {
		message.WriteString(skipTrailer + ": " + strings.Join(q.skipped, ", ") + "\n" + reasonTrailer + ": " + q.why + "\n")
	}
	for _, line := range q.attested.trailers() {
		message.WriteString(line + "\n")
	}
	if settled := r.settler.about(string(tree), q.SHA); settled != "" {
		message.WriteString(settledTrailer + ": " + settled + "\n")
	}
	for _, tr := range trailers {
		if tr != "" {
			message.WriteString(tr + "\n")
		}
	}
	author, email := q.Author, q.email
	if author == "" || email == "" {
		author, email = "trib", tribAddress
	}
	return r.asTrib(context.Background(), message.String(), "-c", "commit.gpgSign=false",
		"-c", "author.name="+author, "-c", "author.email="+email,
		"commit-tree", string(tree), "-p", string(head), "-p", q.SHA)
}

// contains says whether a branch already has a commit.
func (r Repo) contains(ref, commit string) (bool, error) {
	if isID(commit) {
		if n, ok := r.snapshotPast.distance(commit, ref); ok {
			return n >= 0, nil
		}
		// This is only worth a look if it was asked for before.
		if out, ok := r.recall(recent(ref)); ok && historyContains(out, commit) {
			return true, nil
		}
	}
	if on, ok := r.nearAncestor(ref, commit); ok {
		return on, nil
	}
	_, err := r.git("merge-base", "--is-ancestor", commit, ref)
	if exitCode(err) == 1 {
		return false, nil
	}
	return err == nil, err
}

// recent starts each entry with its commit ID. Check the first separately
// so we never copy the entire cached log to give it a separator.
func historyContains(out, commit string) bool {
	const separator = "\x00\n"
	entry := separator + commit + "\n"
	return strings.HasPrefix(out, entry[len(separator):]) || strings.Contains(out, entry)
}
