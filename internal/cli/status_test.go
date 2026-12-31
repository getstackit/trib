package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

func TestSnapshotRendering(t *testing.T) {
	s := engine.Snapshot{Branch: "main", Commits: []engine.Commit{{SHA: "123456789", Title: "example"}}, Stages: []engine.StageSnapshot{
		{Name: "fast", Tagged: "123456789"},
		{Name: "slow", Behind: 1, Checks: []engine.CheckStatus{{Name: "test", State: "waiting"}}},
	}, Queue: &engine.Queue{Error: "offline"}}
	var out bytes.Buffer
	if err := writeStatus(&out, &s); err != nil {
		t.Fatal(err)
	}
	const want = "main is at 12345678 example\n\nfast: up to date, tag at 12345678\n\nslow: not verified yet\n  missing  test\n\nqueue: empty\n  nothing can land: offline\n"
	if out.String() != want {
		t.Fatalf("status = %q", out.String())
	}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if err := writeStatus(w, &s); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error = %v", err)
	}
}

func TestStatusShowsActiveDeploymentAfterRefusal(t *testing.T) {
	now := time.Now()
	s := engine.StageSnapshot{Environment: &engine.EnvironmentSnapshot{
		Running: "aaaaaaaaaa",
		Promotions: []engine.Promotion{
			{Commit: "cccccccccc", State: engine.PromotionStateRefused, Ended: &now, Why: "too late"},
			{Commit: "bbbbbbbbbb", State: engine.PromotionStateDeploying},
		},
	}}
	var out bytes.Buffer
	writeEnvironment(&out, s)
	for _, want := range []string{"deploying bbbbbbbb", "cccccccc was refused", "too late"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("status missing %q: %s", want, out.String())
		}
	}
}

func TestStatusWarningsAndDeployment(t *testing.T) {
	s := engine.Snapshot{Branch: "main", Commits: []engine.Commit{{SHA: "abcdefghij", Title: "update"}}, Skipped: []string{"announce", "someday"}, Stages: []engine.StageSnapshot{
		{Name: "fast", Behind: 1, Checks: []engine.CheckStatus{{Name: "good", Evidence: "0123456789"}}},
		{Name: "production", State: "passed", Environment: &engine.EnvironmentSnapshot{Running: "123456789", Ready: "abcdefghij", Newer: 1, After: "staging"}},
		{Name: "elsewhere", State: "passed", Environment: &engine.EnvironmentSnapshot{Running: "123456789", Ready: "abcdefghij", Newer: 1, After: "staging", Deploys: true, Refused: "it lacks a hotfix"}},
	}}
	var out bytes.Buffer
	if err := writeStatus(&out, &s); err != nil {
		t.Fatal(err)
	}
	const want = `main is at abcdefgh update
trib watch doesn't know someday in trib.yaml and goes on without it; it needs a newer trib there

fast: not verified yet
  proven   good         evidence in 01234567

production: running 12345678, which passed
  abcdefgh passed staging and is 1 commit newer

elsewhere: running 12345678, which passed
  abcdefgh passed staging and is 1 commit newer
  it can't be promoted: it lacks a hotfix
`
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}
