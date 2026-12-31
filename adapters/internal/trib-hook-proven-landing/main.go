// Command trib-hook-proven-landing checks a TRIB release candidate against
// the work it landed in production. It runs in TRIB's watcher image.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var req adapter.PromotionRequest
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		return err
	}
	answer, err := review(context.Background(), req)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(answer)
}

func review(ctx context.Context, req adapter.PromotionRequest) (adapter.PromotionAnswer, error) {
	if req.Version != adapter.Version || req.Event != "promotion" || !git.IsID(req.Commit) || req.Branch == "" {
		return adapter.PromotionAnswer{}, errors.New("expected a promotion request with a branch and full commit ID")
	}
	repo := git.Repository{}
	proven, err := checkedLanding(ctx, repo, req.Branch, req.Commit)
	if err != nil {
		return adapter.PromotionAnswer{}, err
	}
	if proven {
		return adapter.PromotionAnswer{Passed: new(true), Reason: "Landed work it had to check"}, nil
	}
	build, err := equivalentProduction(ctx, repo, req)
	if err != nil {
		return adapter.PromotionAnswer{}, err
	}
	if build != "" {
		proven, err = checkedLanding(ctx, repo, req.Branch, build)
		if err != nil {
			return adapter.PromotionAnswer{}, err
		}
		if proven {
			return adapter.PromotionAnswer{Passed: new(true), Reason: fmt.Sprintf("Production %.8s landed work it had to check. Only ignored files changed since.", build)}, nil
		}
	} else {
		build = req.Commit
	}
	return adapter.PromotionAnswer{Pending: true, Reason: fmt.Sprintf("Waiting for %.8s to land work it had to check", build)}, nil
}

// Production's confidence tag can advance past the running watcher without
// a deployment. Follow the same first-parent changes as the environment check.
func equivalentProduction(ctx context.Context, repo git.Repository, req adapter.PromotionRequest) (string, error) {
	if req.Config == "" {
		return "", nil
	}
	if !git.IsID(req.Config) {
		return "", errors.New("expected the policy's blob ID")
	}
	build, err := repo.Run(ctx, git.Revision("refs/tags/env/production").VerifyCommit()...)
	if err != nil || build == req.Commit {
		return "", err
	}
	data, err := repo.Blob(ctx, req.Config)
	if err != nil {
		return "", err
	}
	policy, err := config.Parse([]byte(data))
	if err != nil || len(policy.Ignore) == 0 {
		return "", err
	}
	args := []string{"rev-list", "-1", "--first-parent", build + ".." + req.Commit, "--"}
	for _, pattern := range policy.Ignore {
		args = append(args, ":(top,exclude,glob)"+pattern)
	}
	if changed, err := repo.Run(ctx, args...); err != nil || changed != "" {
		return "", err
	}
	// An empty range can also mean production is ahead or on another branch.
	line, err := repo.Run(ctx, "rev-list", "--first-parent", req.Commit)
	if err != nil || !slices.Contains(strings.Fields(line), build) {
		return "", err
	}
	return build, nil
}

func checkedLanding(ctx context.Context, repo git.Repository, branch, watcher string) (bool, error) {
	// Use the branch the watcher fetched. Its checkout can be many landings behind.
	out, err := repo.Run(ctx, "log", "--first-parent", "--merges", "--fixed-strings",
		"--grep=trib="+watcher, "-z", "--format=%ce%n%(trailers:key=Trib-Landed,valueonly)",
		"--end-of-options", watcher+"..refs/remotes/origin/"+branch, "--")
	if err != nil {
		return false, err
	}
	for entry := range strings.SplitSeq(out, "\x00") {
		committer, trailers, _ := strings.Cut(entry, "\n")
		if committer != "trib@localhost" {
			continue
		}
		// Both fields must come from the same landing. A count of zero
		// means the watcher reused all the evidence or recovered old checks.
		for line := range strings.Lines(trailers) {
			build, checked := protocol.LandingChecks(strings.Fields(line))
			if build == watcher && checked > 0 {
				return true, nil
			}
		}
	}
	return false, nil
}
