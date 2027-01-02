package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/getstackit/trib/internal/protocol"
)

const afterTrailer = "Trib-After"

func readAfter(body string) string {
	values := said(body, afterTrailer)
	if len(values) == 0 {
		return ""
	}
	if len(values) != 1 || values[0] == "" {
		return "invalid"
	}
	return values[0]
}

// Check the immutable base of this attempt. The push leases that same base
// and the request marker, so neither can change under the decision.
func (r Repo) waitForCommit(head string, q Request) *Verdict {
	if q.After == "" {
		return nil
	}
	sha, branch, _ := strings.Cut(q.After, " ")
	if !isID(sha) || branch == "" || len(strings.Fields(branch)) != 1 {
		return &Verdict{Why: "invalid ordering dependency. Withdraw and submit this work again", Reason: ReasonBranchFirst}
	}
	ok, err := r.contains(head, sha)
	if err != nil {
		return &Verdict{BlockedBy: branch, Reason: ReasonBranchFirst, Why: fmt.Sprintf("cannot verify %s from %s on the target. Check the prerequisite and resubmit", short(sha), branch)}
	}
	if ok {
		return nil
	}
	return &Verdict{BlockedBy: branch, Reason: ReasonBranchFirst, Why: fmt.Sprintf("waiting for %s from %s to land first", short(sha), branch)}
}

// Pin the published tip, never a mutable branch name. A retry or fast-forward
// that contains this commit satisfies the pin. A rewrite needs a new choice.
func (r Repo) pinAfter(ctx context.Context, markers []marker, branch, head, name, base string) (string, error) {
	if name == branch || strings.HasPrefix(name, "-") {
		return "", fmt.Errorf("choose another branch for -after")
	}
	if _, err := r.commands().Run(ctx, "check-ref-format", "refs/heads/"+name); err != nil {
		return "", fmt.Errorf("invalid branch %q", name)
	}
	sha, err := r.ref(protocol.Branches + name)
	if err != nil {
		return "", err
	}
	if sha == "" {
		return "", fmt.Errorf("no published branch %s for -after", name)
	}
	if ok, err := r.contains(base, sha); err != nil || ok {
		return "", err
	}
	if _, ok := requestFor(markers, name, sha); !ok {
		return "", fmt.Errorf("hand over %s first", name)
	}
	seen := map[string]bool{head: true}
	next := map[string]string{}
	for _, m := range markers {
		if m.after != "" {
			next[m.head], _, _ = strings.Cut(m.after, " ")
		}
	}
	for id := sha; id != ""; id = next[id] {
		if seen[id] {
			return "", fmt.Errorf("waiting for %s would create a dependency cycle", name)
		}
		seen[id] = true
		if ok, err := r.contains(id, head); err != nil {
			return "", err
		} else if ok {
			return "", fmt.Errorf("waiting for %s would create a dependency cycle", name)
		}
	}
	return sha + " " + name, nil
}
