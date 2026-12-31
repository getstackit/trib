package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
)

// restack runs Stackit in a disposable clone containing only the selected
// branches. Even an interrupted rebase can't leave the caller midway through
// a stack or change an unsubmitted sibling.
func restack(ctx context.Context, req adapter.RestackRequest) (adapter.RestackAnswer, error) {
	var a adapter.RestackAnswer
	seen := map[string]bool{}
	for name := req.Top; ; {
		if _, err := git(ctx, "", "check-ref-format", "refs/heads/"+name); err != nil || seen[name] || strings.HasPrefix(name, "-") {
			return a, fmt.Errorf("%s isn't a stack above %s", req.Top, req.Parent)
		}
		seen[name] = true
		b, m, err := localBranch(ctx, name)
		if err != nil {
			return a, err
		}
		if name == req.Parent {
			if req.Commit != b.Before || len(a.Branches) == 0 {
				return a, fmt.Errorf("check the corrected parent %s and its tip", name)
			}
			break
		}
		if len(a.Branches) > 0 && a.Branches[len(a.Branches)-1].Base != b.Before {
			return a, fmt.Errorf("%s already changed, restack by hand", name)
		}
		a.Branches = append(a.Branches, b)
		name = m.Parent
	}
	slices.Reverse(a.Branches)
	dir, err := os.MkdirTemp("", "trib-restack-")
	if err != nil {
		return a, err
	}
	defer os.RemoveAll(dir)
	if _, err = git(ctx, "", "clone", "--shared", "--quiet", "--no-checkout", "--single-branch", "--branch", req.Parent, ".", dir); err != nil {
		return a, err
	}
	var refs strings.Builder
	fetch := []string{"fetch", "--quiet", "--no-tags", "--no-write-fetch-head", dir}
	for _, b := range a.Branches {
		fmt.Fprintf(&refs, "create refs/heads/%s %s\ncreate %s %s\n", b.Name, b.Before, b.Ref, b.Old)
		fetch = append(fetch, "refs/heads/"+b.Name, b.Ref)
	}
	if _, err = git(ctx, refs.String(), "-C", dir, "update-ref", "--stdin"); err != nil {
		return a, err
	}
	if _, err = git(ctx, "", "-C", dir, "config", "stackit.trunk", req.Parent); err != nil {
		return a, err
	}
	for _, key := range []string{"user.name", "user.email"} {
		if v, e := git(ctx, "", "config", "--get", key); e == nil {
			if _, err = git(ctx, "", "-C", dir, "config", key, strings.TrimSpace(v)); err != nil {
				return a, err
			}
		}
	}
	if _, err = git(ctx, "", "-C", dir, "reset", "--hard", req.Commit); err != nil {
		return a, err
	}
	cmd := exec.CommandContext(ctx, executable, "restack", "--branch", a.Branches[0].Name, "--upstack", "--json", "--no-interactive")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	var report struct {
		Status string `json:"status"`
	}
	if err != nil || json.Unmarshal(out, &report) != nil || report.Status != "success" {
		return a, fmt.Errorf("stackit couldn't restack through %s. Resolve it with stackit restack in your checkout\n%s", req.Top, strings.TrimSpace(string(out)))
	}
	for i := range a.Branches {
		b := &a.Branches[i]
		revs, err := git(ctx, "", "-C", dir, "rev-parse", "refs/heads/"+b.Name, b.Ref)
		if err != nil {
			return a, err
		}
		b.After, b.New, _ = strings.Cut(strings.TrimSpace(revs), "\n")
	}
	_, err = git(ctx, "", fetch...)
	return a, err
}

func localBranch(ctx context.Context, name string) (adapter.RestackedBranch, metadata, error) {
	var m metadata
	b := adapter.RestackedBranch{Name: name, Ref: remoteRefs + name}
	pair, err := git(ctx, "", "rev-parse", "refs/heads/"+name, b.Ref)
	if err != nil {
		return b, m, fmt.Errorf("check that %s is tracked locally by Stackit: %w", name, err)
	}
	b.Before, b.Old, _ = strings.Cut(strings.TrimSpace(pair), "\n")
	data, err := git(ctx, "", "cat-file", "blob", b.Old)
	if err != nil {
		return b, m, err
	}
	if err = json.Unmarshal([]byte(data), &m); err != nil {
		return b, m, err
	}
	b.Base = m.Base
	local := "refs/stackit/local-metadata/" + name
	var flags struct {
		Frozen bool `json:"frozen"`
	}
	if known, err := git(ctx, "", "for-each-ref", "--format=%(refname)", local); err != nil {
		return b, m, err
	} else if known != "" {
		data, err = git(ctx, "", "cat-file", "blob", local)
		if err != nil {
			return b, m, err
		}
		if err = json.Unmarshal([]byte(data), &flags); err != nil {
			return b, m, err
		}
	}
	if flags.Frozen || m.Lock != "" || m.Type == "worktree-anchor" || m.PR.State == "MERGED" || m.PR.State == "CLOSED" {
		return b, m, fmt.Errorf("branch %s in Stackit is frozen, locked, closed or a worktree anchor", name)
	}
	return b, m, nil
}
