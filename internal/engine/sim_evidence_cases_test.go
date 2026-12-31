package engine

import (
	"flag"
	"strings"
	"testing"
	"time"
)

var evidenceCases = flag.String("sim.evidence", "", "Evidence counterexamples from script/formal")

func TestEvidenceCounterexamples(t *testing.T) {
	runCounterexamples(t, *evidenceCases, protocolCase.replayEvidence)
}

func (s protocolCase) replayEvidence(t *testing.T) {
	ctx := t.Context()
	var f *fixture
	if s.Fault == "mute" {
		a, b := muteFixture(t)
		now := time.Now()
		publishMutes(t, a, []Mute{{Check: "good", Group: "s", Name: "shaky", Time: now, Until: now.Add(muteTime)}})
		if _, _, err := b.sync(ctx, "main"); err != nil {
			t.Fatal(err)
		}
		f = b
		f.write("fail-shaky", "")
		f.recordStaged("a muted failure")
	} else {
		f = newFixture(t)
		f.withParts("checks:\n  good:\n    run: echo ran >> LOG\n    files: [web]\n    with: {TZ: UTC}\nstages:\n  - {name: fast, checks: [good]}\n")
	}
	f.decide()
	f.live = &reporter{stage: "fast", wake: make(chan struct{}, 1)}
	found := passes{}
	head := f.git("rev-parse", "HEAD")
	plan := func() plannedCheck {
		t.Helper()
		config, err := f.repo.config(head)
		if err != nil {
			t.Fatal(err)
		}
		checks, err := f.planChecks(config, config.Stages[0], head, found)
		if err != nil || len(checks) != 1 {
			t.Fatalf("plan: %+v %v", checks, err)
		}
		return checks[0]
	}
	run := func(c plannedCheck, muted bool) {
		t.Helper()
		lines, err := f.runChecks(ctx, head, []plannedCheck{c}, nil)
		if err != nil || len(lines) != 1 || strings.Contains(lines[0], "muted=") != muted {
			t.Fatalf("expected fresh result: %v %v", lines, err)
		}
	}
	original := plan()
	var chosen plannedCheck
	var preview earlyChecks
	on := thisPlatform
	verified := false
	for i, action := range s.Actions {
		t.Logf("%d %s", i+1, action)
		switch action {
		case "Local", "Elsewhere":
			if action == "Elsewhere" {
				on = elsewhere
			}
		case "Preview":
			// A running speculative job acknowledges cancellation synchronously.
			done := make(chan struct{})
			preview = earlyChecks{original.name: {check: original, done: done, stop: func() { close(done) }}}
			preview.retain([]plannedCheck{original})
			if len(preview) != 1 {
				t.Fatal("matching preview rejected")
			}
		case "Deliver":
			line := trailer(original.name, original.key, time.Second, on)
			found.add(parseTrailers(line)[0], head)
			if (f.proof(original, found) != "") != (on == thisPlatform) {
				t.Fatal("unexpected platform decision")
			}
		case "Parameter", "File", "Unrelated", "OtherInputs":
			f.write("notes", "another commit")
			switch action {
			case "Parameter":
				cfg := f.git("show", "HEAD:trib.yaml")
				f.write("trib.yaml", strings.Replace(cfg, "UTC", "Europe/Paris", 1)+"\n")
			case "File", "OtherInputs":
				f.write("web/a", "changed")
			}
			f.recordStaged(action)
			head = f.git("rev-parse", "HEAD")
			if action != "OtherInputs" {
				continue
			}
			chosen = plan()
			if chosen.key == original.key {
				t.Fatal("retry used the same inputs")
			}
			run(chosen, false)
			verified = s.Fault == "other" && f.disproved("fast", original.key)
		case "Plan":
			chosen = plan()
			if preview != nil {
				preview.retain([]plannedCheck{chosen})
				if len(preview) != 0 {
					t.Fatal("retained a job for different inputs")
				}
				verified = s.Fault == "preview"
			} else if (chosen.evidence != "") != (s.Fault == "stale") {
				t.Fatalf("unexpected selected evidence %q", chosen.evidence)
			} else if s.Fault == "parameter" {
				verified = chosen.key != original.key
			}
			continue
		case "Disprove":
			f.live.cleaned(CleanCheck{Failed: []string{original.name}}, Timing{}, nil, []Disproof{{Check: original.name, Key: original.key, Time: time.Now()}})
			if !f.disproved("fast", original.key) {
				t.Fatal("disproof not recorded")
			}
		case "Muted":
			run(original, true)
			verified = s.Fault == "mute" && f.disproved("fast", original.key)
		case "Use":
			if chosen.key != original.key {
				t.Fatal("unrelated change invalidated the key")
			}
			run(chosen, false)
			if f.ran() != "ran" {
				t.Fatal("skipped a required check")
			}
			verified = s.Fault == "platform" || s.Fault == "stale" && !f.disproved("fast", original.key)
		default:
			t.Fatalf("unsupported Evidence action %q", action)
		}
	}
	if !verified {
		t.Fatalf("did not verify %s with %v", s.Fault, s.Actions)
	}
}
