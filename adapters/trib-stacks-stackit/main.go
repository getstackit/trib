// Command trib-stacks-stackit tells trib which branches build on which, from what
// stackit (https://github.com/getstackit/stackit) keeps in the repository. It needs
// neither stackit nor access to GitHub, because `stackit submit` pushes one ref for
// each branch.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"

	"github.com/getstackit/trib/adapter"
)

const (
	remoteRefs = "refs/stackit/metadata/"
	// copyRefs keeps the remote's answers apart from the metadata of someone who
	// uses stackit in this clone, who may have changes to push.
	copyRefs = "refs/trib/stackit/metadata/"
)

// metadata is the part of a branch's metadata that matters here. stackit describes
// all of it in docs/metadata.md.
type metadata struct {
	Scope  string `json:"scope"`
	Parent string `json:"parentBranchName"`
	Base   string `json:"parentBranchRevision"`
	Type   string `json:"branchType"`
	Lock   string `json:"lockReason"`
	PR     struct {
		Number int    `json:"number"`
		State  string `json:"state"`
	} `json:"prInfo"`
}

func main() { adapter.StacksWithLocal(stacks, prepare, finish, restack) }

func stacks(ctx context.Context, req adapter.StacksRequest) (a adapter.StacksAnswer, err error) {
	prefix := copyRefs
	if req.Ask == "local-stacks" {
		prefix = remoteRefs
	} else if _, err := git(ctx, "", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--prune",
		req.Remote, "+"+remoteRefs+"*:"+copyRefs+"*"); err != nil {
		return a, err
	}
	known, err := read(ctx, prefix)
	if err != nil {
		return a, err
	}
	for _, name := range req.Branches {
		if on := parent(known, name); on != "" {
			b := adapter.StackedBranch{Name: name, On: on, Scope: scope(known, name)}
			if req.Ask == "local-stacks" && known[name].PR.State == "OPEN" {
				b.Pull = known[name].PR.Number
			}
			// stackit sets its other reasons while it lands a stack, also when trib asks it to.
			if known[name].Lock == "user" {
				b.Locked = "it is locked in Stackit. Run stackit unlock on " + name
			}
			a.Branches = append(a.Branches, b)
		}
	}
	return a, nil
}

// Inherit through worktree anchors before flattening the parent chain.
func scope(known map[string]metadata, name string) string {
	seen := map[string]bool{}
	for name != "" && !seen[name] {
		seen[name] = true
		m := known[name]
		switch m.Scope {
		case "none", "clear":
			return ""
		case "":
			name = m.Parent
		default:
			return m.Scope
		}
	}
	return ""
}

// parent returns the branch that another builds on. It passes over those that are only
// there to hold a worktree, and those that have been merged.
func parent(known map[string]metadata, name string) string {
	seen := map[string]bool{name: true}
	on := known[name].Parent
	for on != "" && !seen[on] {
		seen[on] = true
		m, ok := known[on]
		if !ok || m.Parent == "" || m.Type != "worktree-anchor" && m.PR.State != "MERGED" {
			break
		}
		on = m.Parent
	}
	return on
}

// read returns the metadata of every branch.
func read(ctx context.Context, prefix string) (map[string]metadata, error) {
	out, err := git(ctx, "", "for-each-ref", "--format=%(objectname) %(refname)", prefix)
	if err != nil {
		return nil, err
	}
	var ids strings.Builder
	var names []string
	for line := range strings.Lines(out) {
		id, ref, _ := strings.Cut(strings.TrimSpace(line), " ")
		ids.WriteString(id + "\n")
		names = append(names, strings.TrimPrefix(ref, prefix))
	}
	if out, err = git(ctx, ids.String(), "cat-file", "--batch"); err != nil {
		return nil, err
	}
	known := map[string]metadata{}
	r := bufio.NewReader(strings.NewReader(out))
	for _, name := range names {
		header, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		f := strings.Fields(header) // the id, the type and the size
		if len(f) != 3 {
			return nil, fmt.Errorf("unexpected output from git cat-file: %q", header)
		}
		size, err := strconv.Atoi(f[2])
		if err != nil {
			return nil, err
		}
		data := make([]byte, size+1) // and a newline
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, err
		}
		var m metadata
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("the metadata of %s: %w", name, err)
		}
		known[name] = m
	}
	return known, nil
}

func git(ctx context.Context, input string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		err = fmt.Errorf("git %s: %w\n%s", args[0], err, bytes.TrimSpace(exit.Stderr))
	}
	return string(out), err
}
