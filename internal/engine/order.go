package engine

import (
	"fmt"
	"strings"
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
