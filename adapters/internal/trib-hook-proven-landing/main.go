// Command trib-hook-proven-landing checks a TRIB release candidate against
// the work it landed in production. It runs in TRIB's watcher image.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/getstackit/trib/adapter"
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

var commitID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

func review(ctx context.Context, req adapter.PromotionRequest) (adapter.PromotionAnswer, error) {
	if req.Version != adapter.Version || req.Event != "promotion" || !commitID.MatchString(req.Commit) || req.Branch == "" {
		return adapter.PromotionAnswer{}, errors.New("expected a promotion request with a branch and full commit ID")
	}
	// Use the branch the watcher fetched. Its checkout can be many landings behind.
	version := "trib=" + req.Commit
	out, err := exec.CommandContext(ctx, "git", "log", "--first-parent", "--merges", "--fixed-strings",
		"--grep= "+version+" ", "-z", "--format=%ce%n%(trailers:key=Trib-Landed,valueonly)",
		"--end-of-options", req.Commit+"..refs/remotes/origin/"+req.Branch, "--").Output()
	if err != nil {
		return adapter.PromotionAnswer{}, err
	}
	for entry := range strings.SplitSeq(string(out), "\x00") {
		committer, trailers, _ := strings.Cut(entry, "\n")
		if committer != "trib@localhost" {
			continue
		}
		// Both fields must come from the same landing. A count of zero
		// means the watcher reused all the evidence or recovered old checks.
		for line := range strings.Lines(trailers) {
			_, rest, found := strings.Cut(line, " "+version+" checked=")
			if !found {
				continue
			}
			value, _, _ := strings.Cut(strings.TrimSpace(rest), " ")
			if n, err := strconv.Atoi(value); err == nil && n > 0 {
				return adapter.PromotionAnswer{Passed: new(true), Reason: "Landed work it had to check"}, nil
			}
		}
	}
	return adapter.PromotionAnswer{Pending: true, Reason: fmt.Sprintf("Waiting for %.8s to land work it had to check", req.Commit)}, nil
}
