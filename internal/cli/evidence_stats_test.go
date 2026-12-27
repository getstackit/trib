package cli

import (
	"flag"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/engine"
)

func TestEvidenceStats(t *testing.T) {
	var out strings.Builder
	s := &engine.EvidenceStats{Runs: 2, SavedSeconds: 65, RanSeconds: 65, Unchecked: 1, MissingOnly: 1,
		Checks: map[string]*engine.EvidenceCounts{"test": {Missing: 1, Reused: 1, Seconds: 65, MissingSeconds: 65}, "page": {WithoutSeconds: 2, Elsewhere: 1, ElsewhereSeconds: 7}},
		Agents: map[string]*engine.TipCoverage{"editor": {Tips: 2, Checks: 4, Proven: 3}},
		Files:  map[string]int{"b": 3, "a": 3}}
	if err := writeEvidenceStats(&out, s, "main", []string{"*.txt"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2 landing runs", "50%", "1 needed no checks", "1m5s", "*.txt", "2s", "another platform took 7s", "3 of 4 (75%)", "editor"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	if strings.Index(out.String(), "\"a\"") >= strings.Index(out.String(), "\"b\"") {
		t.Fatal(out.String())
	}
	if strings.Contains(out.String(), "Shadow predictions") {
		t.Fatal(out.String())
	}
	if strings.Contains(out.String(), "ran again though") {
		t.Fatal(out.String())
	}
	s.Checks["page"].Unusual = &engine.UnusualRuns{Mostly: "*.js", Of: 9, Runs: 1, Seconds: 80, Files: map[string]int{"src/seldom": 1}}
	s.Checks["test"].Unusual = &engine.UnusualRuns{Mostly: "*.go", Of: 9, Runs: 3, Seconds: 90, Files: map[string]int{"e": 1, "d": 1, "c": 1, "z": 3}}
	s.Checks["test"].Shadow = map[string]*engine.PredictionCounts{
		"queue<4": {Samples: 3, Changed: 2, Matches: 1, Covered: 1, AgentSeconds: 34, MissedSeconds: 14, WorkerSeconds: 33},
	}
	s.Checks["test"].Trials = &engine.TrialCounts{Attempts: 4, Passed: 2, Stopped: 1, Matched: 1, Seconds: 42, WaitedSeconds: 60}
	out.Reset()
	if err := writeEvidenceStats(&out, s, "main", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(strings.Fields(out.String()), " "), "test queue<4 3 2 1 1 34s 14s 33s") {
		t.Fatal(out.String())
	}
	if !strings.Contains(strings.Join(strings.Fields(out.String()), " "), "test 4 2 1 1 1 42s 15s") {
		t.Fatal(out.String())
	}
	if !strings.Contains(strings.Join(strings.Fields(out.String()), " "), `test *.go 3 of 9 1m30s "z" 3, "c" 1, "d" 1, 1 more`) || strings.Contains(out.String(), "src/seldom") {
		t.Fatal(out.String())
	}
	for _, args := range []string{"-stats -in-toto", "-stats HEAD", "-stats -since -1m", "-json", "-n 100", "-without *.txt"} {
		if err := evidenceCommand(t.Context(), flag.NewFlagSet("evidence", flag.ContinueOnError), strings.Fields(args)); err == nil {
			t.Fatal(args)
		}
	}
}
