package adapter

import (
	"context"
	"errors"
	"fmt"
)

// RestackRequest asks for a new line of commits above a corrected parent.
// The adapter may add objects but must not move any refs in this repository.
type RestackRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"` // "restack"
	Parent  string `json:"parent"`
	Commit  string `json:"commit"` // corrected parent
	Top     string `json:"top"`
}

type RestackAnswer struct {
	Branches []RestackedBranch `json:"branches"` // bottom up, excluding the parent
}

type RestackedBranch struct {
	Name   string `json:"name"`
	Base   string `json:"base"` // old parent commit
	Before string `json:"before"`
	After  string `json:"after"`
	// A tool that tracks bases in Git can move one metadata ref with the branch.
	Ref string `json:"ref,omitempty"`
	Old string `json:"old,omitempty"`
	New string `json:"new,omitempty"`
}

func (RestackAnswer) needs() string { return "branches" }

func (a RestackAnswer) check() error {
	if len(a.Branches) == 0 {
		return errors.New("nothing to restack")
	}
	seen := map[string]bool{}
	for i, b := range a.Branches {
		if b.Name == "" || seen[b.Name] || i > 0 && a.Branches[i-1].Before != b.Base {
			return fmt.Errorf("invalid restack chain at %q", b.Name)
		}
		seen[b.Name] = true
		if !fullHash.MatchString(b.Base) || !fullHash.MatchString(b.Before) || !fullHash.MatchString(b.After) || b.Before == b.After {
			return fmt.Errorf("missing or unchanged commits for %s", b.Name)
		}
		if b.Ref != "" && (!fullHash.MatchString(b.Old) || !fullHash.MatchString(b.New)) {
			return fmt.Errorf("missing metadata for %s", b.Name)
		}
	}
	return nil
}

// StacksWithLocal also handles read-only questions about the client's own branches.
func StacksWithLocal(stacks func(context.Context, StacksRequest) (StacksAnswer, error),
	prepare func(context.Context, PrepareRequest) (StackPlan, error),
	finish func(context.Context, FinishRequest) (FinishAnswer, error),
	restack func(context.Context, RestackRequest) (RestackAnswer, error)) {
	run(func(ctx context.Context) error {
		return oneOf(ctx, on("stacks", stacks), on("local-stacks", stacks), on("prepare", prepare), on("finish", finish), on("restack", restack))
	})
}

// StacksThatRestack also lets the client repair a queued stack.
func StacksThatRestack(stacks func(context.Context, StacksRequest) (StacksAnswer, error),
	prepare func(context.Context, PrepareRequest) (StackPlan, error),
	finish func(context.Context, FinishRequest) (FinishAnswer, error),
	restack func(context.Context, RestackRequest) (RestackAnswer, error)) {
	run(func(ctx context.Context) error {
		return oneOf(ctx, on("stacks", stacks), on("prepare", prepare), on("finish", finish), on("restack", restack))
	})
}
