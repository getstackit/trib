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
	"time"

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
	proof, err := proofFor(ctx, repo, req.Branch, req.Commit)
	if err != nil {
		return adapter.PromotionAnswer{}, err
	}
	if !proof.complete() {
		build, err := equivalentProduction(ctx, repo, req)
		if err != nil {
			return adapter.PromotionAnswer{}, err
		}
		if build != "" {
			// Both observations must come from one build, even for ignored changes.
			proof, err = proofFor(ctx, repo, req.Branch, build)
			if err != nil {
				return adapter.PromotionAnswer{}, err
			}
		}
	}
	return proof.answer(req.Commit), nil
}

type releaseProof struct {
	build    string
	landed   bool
	verified string
	running  *cleaning // a full check that this build has under way
}

type cleaning struct {
	Commit  string    `json:"commit"`
	By      string    `json:"by"`
	Started time.Time `json:"started"`
	Check   string    `json:"check"`
	Done    int       `json:"done"`
	Of      int       `json:"of"`
}

func (p releaseProof) complete() bool { return p.landed && p.verified != "" }

func (p releaseProof) answer(candidate string) adapter.PromotionAnswer {
	build := fmt.Sprintf("%.8s", p.build)
	landing := adapter.PromotionNeed{Name: "A landed change", State: adapter.NeedPassed, Reason: "Production landed a change while it ran " + build + "."}
	if !p.landed {
		landing.State = adapter.NeedWaiting
		landing.Reason = "Production has to land a change while it runs " + build + ". Any change will do, but somebody has to land one."
	}
	check := adapter.PromotionNeed{Name: "A full check", State: adapter.NeedPassed, Reason: "Production ran it " + p.verified + "."}
	switch {
	case p.verified != "":
	case p.running != nil:
		check.State, check.Started = adapter.NeedRunning, &p.running.Started
		check.Reason = fmt.Sprintf("Production is running every check again, without earlier results: %d of %d done, now %s. You needn’t do anything, but work that lands can make it start over, for up to an hour.",
			p.running.Done, p.running.Of, p.running.Check)
	default:
		check.State = adapter.NeedWaiting
		check.Reason = "Production has to run every check again, without earlier results. It starts by itself, usually within an hour of new work landing."
	}
	answer := adapter.PromotionAnswer{Needs: []adapter.PromotionNeed{landing, check}}
	var waits []string
	if !p.landed {
		waits = append(waits, "a change to land on "+build)
	}
	if p.verified == "" {
		what := "a full check by " + build
		if p.running != nil {
			what += ", which is running"
		}
		waits = append(waits, what)
	}
	if answer.Pending = len(waits) > 0; answer.Pending {
		answer.Reason = "waiting for " + strings.Join(waits, " and ")
	} else {
		answer.Passed = new(true)
		answer.Reason = build + " landed a change and ran a full check " + p.verified
	}
	if candidate != p.build {
		answer.Reason += " · Only ignored files changed since"
	}
	return answer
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

func proofFor(ctx context.Context, repo git.Repository, branch, watcher string) (releaseProof, error) {
	proof := releaseProof{build: watcher}
	// Use the branch the watcher fetched. Its checkout can be many landings behind.
	out, err := repo.Run(ctx, "log", "--first-parent", "--merges", "--fixed-strings",
		"--grep=trib="+watcher, "-z", "--format=%ce%n%(trailers:key="+protocol.LandedTrailer+",valueonly)",
		"--end-of-options", watcher+"..refs/remotes/origin/"+branch, "--")
	if err != nil {
		return proof, err
	}
	for entry := range strings.SplitSeq(out, "\x00") {
		committer, trailers, _ := strings.Cut(entry, "\n")
		if committer != "trib@localhost" {
			continue
		}
		// Both fields must come from the same landing. A count of zero
		// means the watcher reused all the evidence or recovered old checks.
		for line := range strings.Lines(trailers) {
			p := protocol.ParseLanding(line).Proof
			if p != nil && p.Build == watcher {
				proof.landed = true
				if p.Checked > 0 {
					proof.verified = "during landing"
					return proof, nil
				}
			}
		}
	}
	proof.verified, proof.running, err = cleanVerification(ctx, repo, branch, watcher)
	return proof, err
}

// Only a complete clean run can stand in for running checks during landing.
// The heartbeat may already describe a different watcher when a report arrives.
func cleanVerification(ctx context.Context, repo git.Repository, branch, watcher string) (verified string, running *cleaning, err error) {
	const fast, soak = protocol.Live + "fast", protocol.Live + "soak"
	refs, err := repo.Run(ctx, "for-each-ref", "--format=%(refname) %(objectname)", fast, soak)
	if err != nil {
		return "", nil, err
	}
	for line := range strings.Lines(refs) {
		ref, id, _ := strings.Cut(strings.TrimSpace(line), " ")
		if ref != fast && ref != soak {
			continue
		}
		data, err := repo.Blob(ctx, id+":report.json")
		if err != nil {
			return "", nil, err
		}
		var report struct {
			Clean struct {
				VerifiedBy string   `json:"verified_by"`
				Commit     string   `json:"commit"`
				Passed     string   `json:"passed"`
				Failed     []string `json:"failed"`
			} `json:"clean"`
			Cleaning *cleaning `json:"cleaning"`
			Updated  time.Time `json:"updated"`
		}
		if err := json.Unmarshal([]byte(data), &report); err != nil {
			return "", nil, err
		}
		// A watcher that stopped may not have lived to take this back. It repeats it each minute.
		if now := report.Cleaning; now != nil && now.By == watcher && running == nil && time.Since(report.Updated) < 3*time.Minute {
			running = now
		}
		c := report.Clean
		if c.VerifiedBy != watcher || !git.IsID(c.Commit) || c.Commit != c.Passed || len(c.Failed) != 0 {
			continue
		}
		// Stage refs are shared. Exclude checks of unrelated work.
		history, err := repo.Run(ctx, "rev-list", "--first-parent", "--end-of-options", "refs/remotes/origin/"+branch, "--")
		if err != nil {
			return "", nil, err
		}
		if slices.Contains(strings.Fields(history), c.Commit) {
			return fmt.Sprintf("in %s on %.8s", strings.TrimPrefix(ref, protocol.Live), c.Commit), nil, nil
		}
	}
	return "", running, nil
}
