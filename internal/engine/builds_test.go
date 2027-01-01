package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

// builder installs an adapter that keeps what it is asked, and then does what the script says.
func builder(t *testing.T, name, script string) (asked string) {
	t.Helper()
	asked = filepath.Join(t.TempDir(), "asked")
	install(t, "trib-exec-"+name, fmt.Sprintf("#!/bin/sh\ncat >> '%s'\necho >> '%[1]s'\n%s\n", asked, script))
	return asked
}

func built(name, commit string) CheckJob {
	return CheckJob{Check: "test", Command: "echo here", Commit: commit, Kind: "fast", RunsOn: name, Keep: true, Limit: time.Minute, Began: time.Unix(0, 0)}
}

func TestAnotherSystemRunsAMergeThatIsOnNoBranch(t *testing.T) {
	a := newFixture(t)
	a.git("init", "-q", "--bare", a.repo.Dir+"/../remote.git")
	a.git("remote", "add", "origin", a.repo.Dir+"/../remote.git")
	old := fmt.Sprintf("%s%d-old", protocol.Builds, time.Now().Add(-7*time.Hour).Unix())
	a.git("push", "-q", "origin", "HEAD:"+old)
	p, _ := pooled(t, a)
	p.builds.target = "main"
	commit := a.git("commit-tree", "HEAD^{tree}", "-m", "a merge")
	asked := builder(t, "there", `git ls-remote origin 'refs/trib/builds/*' > there
echo "it says this" >&2
echo '{"passed": true, "seconds": 2, "queue": 3, "setup": 4, "on": "linux/amd64"}'`)
	job := built("there", commit)
	job.Tape = &Tape{}
	var turns []Turn
	job.Turn = func(turn Turn) { turns = append(turns, turn) }
	var out bytes.Buffer
	queued := make(chan struct{})
	res, err := p.runQueued(t.Context(), job.scheduled(), &out, queued) // there are no workers
	<-queued
	if err != nil || !res.Passed() || res.Run != 2*time.Second || res.Queue != 3*time.Second || res.Setup != 4*time.Second || res.on != "linux/amd64" || res.worker != "there" {
		t.Errorf("%+v, %v", res, err)
	}
	if text, _, _, _ := job.Tape.Since(0); out.String() != "it says this\n" || text != out.String() {
		t.Errorf("printed %q, and while it ran %q", &out, text)
	}
	if len(turns) != 1 || !turns[0].Running || turns[0].Worker != "there" {
		t.Error(turns)
	}
	during, _ := os.ReadFile(filepath.Join(a.repo.Dir, "there"))
	if !strings.HasPrefix(string(during), commit+"\t"+protocol.Builds) || strings.Count(string(during), "\n") != 1 {
		t.Errorf("the remote had %q", during)
	}
	if left := a.git("ls-remote", "origin", protocol.Builds+"*"); left != "" {
		t.Errorf("the remote still has %s", left)
	}
	said, _ := os.ReadFile(asked)
	for _, want := range []string{`"ask":"exec"`, `"target":"main"`, `"check":"test"`, commit, `"command":"echo here"`, `"began":"1970-01-01T00:00:00Z"`, `"limit":60`} {
		if !strings.Contains(string(said), want) {
			t.Errorf("it wasn't asked with %s: %s", want, said)
		}
	}
}

func buildsOn(t *testing.T) (*fixture, *Pool, string) {
	t.Helper()
	a, _ := twoMachines(t)
	p, address := pooled(t, a)
	return a, p, address
}

func TestNamedWorkerNeverFallsBack(t *testing.T) {
	a, p, address := buildsOn(t)
	worker(t, a, address, "fast=2", 2)
	builder(t, "down", `echo "offline" >&2; exit 1`)
	for _, name := range []string{"down", "missing"} {
		var out bytes.Buffer
		job := built(name, a.git("rev-parse", "HEAD")).scheduled()
		res, err := p.Run(t.Context(), job, &out)
		if err == nil || !strings.Contains(err.Error(), name) || res.Passed() || strings.Contains(out.String(), "here") {
			t.Errorf("%+v %v %q", res, err, &out)
		}
		if _, err := newLocal(a.repo, 1).Run(t.Context(), job, &out); err == nil {
			t.Error("ran locally")
		}
	}
}

func TestBrokenWorkerDoesNotDecideOrRetryACheck(t *testing.T) {
	a, p, _ := buildsOn(t)
	head := a.git("rev-parse", "HEAD")
	for name, script := range map[string]string{
		"pass":    `echo '{"passed":true}'; exit 1`,
		"fail":    `echo '{"passed":false}'; exit 75`,
		"partial": `echo '{"passed":true'`,
	} {
		asked := builder(t, "broken-"+name, script)
		job := built("broken-"+name, head)
		job.Sure = true
		res, err := p.Run(t.Context(), job.scheduled(), &bytes.Buffer{})
		if err == nil || untold(err) != nil || res.Passed() || res.outcome == jobFailedTwice {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
		if said, err := os.ReadFile(asked); err != nil || bytes.Count(said, []byte("\n")) != 1 {
			t.Errorf("%s: asked %s, %v", name, said, err)
		}
	}
}

func TestAFailureElsewhereRunsAgainFromNothing(t *testing.T) {
	a, p, _ := buildsOn(t)
	head := a.git("rev-parse", "HEAD")
	const fails = `echo '{"passed": false, "seconds": 1}'`
	for name, c := range map[string]struct {
		script string
		sure   bool
		want   jobOutcome
		asks   int
	}{
		"once":  {`echo "broken" >&2; ` + fails, false, jobFailed, 1},
		"twice": {`echo "broken" >&2; ` + fails, true, jobFailedTwice, 2},
		"fluke": {`echo "broken" >&2
if [ -e fluke ]; then echo '{"passed": true, "seconds": 1}'; else touch fluke; ` + fails + `; fi`, true, jobPassed, 2},
	} {
		asked := builder(t, "fails-"+name, c.script)
		job := built("fails-"+name, head)
		doubts := 0
		job.Sure, job.Doubt = c.sure, func(output []byte, _ time.Duration) {
			if doubts++; string(output) != "broken\n" {
				t.Errorf("%s: the doubt is about %q", name, output)
			}
		}
		var out bytes.Buffer
		res, err := p.Run(t.Context(), job.scheduled(), &out)
		if err != nil || res.outcome != c.want || doubts != c.asks-1 || out.String() != "broken\n" || (c.want == jobPassed) != (res.First != "") {
			t.Errorf("%s: %+v, %v, %d doubts, %q", name, res, err, doubts, &out)
		}
		said, _ := os.ReadFile(asked)
		if strings.Count(string(said), "\n") != c.asks || strings.Count(string(said), `"fresh":true`) != c.asks-1 {
			t.Errorf("%s: asked %s", name, said)
		}
	}
	builder(t, "untold", `echo "no network" >&2; echo '{"passed": false, "untold": true, "seconds": 1}'`)
	_, err := p.Run(t.Context(), built("untold", head).scheduled(), &bytes.Buffer{})
	if u, ok := errors.AsType[*Untold](err); !ok || u.Said != "no network" {
		t.Error(err)
	}
	builder(t, "late", `echo '{"passed": false, "late": true, "seconds": 61}'`)
	if res, err := p.Run(t.Context(), built("late", head).scheduled(), &bytes.Buffer{}); err != nil || res.Late != 61*time.Second || res.Passed() {
		t.Errorf("%+v, %v", res, err)
	}
}

// The hourly check from nothing is worth nothing if the other system answers from its cache.
func TestAnotherSystemStartsFromNothingWhenAsked(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", "checks:\n  good: {run: 'false', files: [trib.yaml], runs_on: hourly}\nstages:\n  - name: fast\n    checks: [good]\n")
	a.git("add", "trib.yaml")
	a.git("commit", "-q", "--amend", "--no-edit")
	_, b := shareFixture(t, a)
	pooled(t, a)
	asked := builder(t, "hourly", `echo '{"passed": true, "seconds": 2, "on": "linux/amd64"}'`)
	a.schedule.interval = time.Millisecond
	stop := a.watch()
	eventually(t, "it passes from nothing", func() bool { c := b.see().Clean; return c != nil && c.Passed != "" })
	stop()
	said, _ := os.ReadFile(asked)
	runs := strings.Split(strings.TrimSpace(string(said)), "\n")
	if len(runs) < 2 || !strings.Contains(runs[0], `"check":"good"`) || strings.Contains(runs[0], `"fresh":true`) || !strings.Contains(runs[1], `"fresh":true`) {
		t.Errorf("asked %q\n%s", runs, a.out)
	}
}

func TestStopsAnotherSystemWhenNobodyWaits(t *testing.T) {
	a, p, _ := buildsOn(t)
	dir := t.TempDir()
	builder(t, "slow", fmt.Sprintf(`trap 'touch %[1]s/stopped; exit 1' TERM
touch %[1]s/began
while :; do sleep 0.05; done`, dir))
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		for {
			if _, err := os.Stat(dir + "/began"); err == nil || ctx.Err() != nil {
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	if _, err := p.Run(ctx, built("slow", a.git("rev-parse", "HEAD")).scheduled(), &bytes.Buffer{}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := os.Stat(dir + "/stopped"); err != nil {
		t.Error("the adapter had no time to stop what it started")
	}
	if left := a.git("ls-remote", "origin", protocol.Builds+"*"); left != "" {
		t.Errorf("the remote still has %s", left)
	}
}

func TestAStagePassesOnAnotherSystem(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", "checks:\n  good: {run: 'false', runs_on: whole}\nstages:\n  - name: fast\n    checks: [good]\n")
	a.git("add", "trib.yaml")
	a.git("commit", "-q", "--amend", "--no-edit")
	shareFixture(t, a)
	pooled(t, a)
	builder(t, "whole", `echo '{"passed": true, "seconds": 2, "on": "linux/amd64"}'`)
	if err := a.Run(t.Context(), "main", "fast"); err != nil {
		t.Fatalf("%v\n%s", err, a.out)
	}
	if a.git("rev-parse", "confidence/fast^{commit}") != a.git("rev-parse", "main") {
		t.Error(a.out)
	}
}

func TestLocalCommitDefersNamedChecks(t *testing.T) {
	a := newFixture(t)
	a.write("trib.yaml", "checks: {verify: {run: 'false', runs_on: elsewhere}}\nstages: [{name: fast, checks: [verify]}]\n")
	a.git("add", "trib.yaml")
	if err := a.Check(t.Context(), CommitOptions{Only: []string{"verify"}}); err == nil {
		t.Fatal("explicit check silently skipped")
	}
	s, err := a.staging(CommitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	trailers, err := a.checkStaged(t.Context(), s, &out, nil)
	if err != nil || len(trailers) != 0 || !strings.Contains(out.String(), "defer verify") {
		t.Fatal(trailers, err, out.String())
	}
}

func TestOnDemandStepDoesNotRetryOrUseLocalSecrets(t *testing.T) {
	a, p, _ := buildsOn(t)
	p.checksOnly = true // connected workers are restricted, the separate adapter can still release
	for name, script := range map[string]string{
		"passed":    `echo '{"passed":true}'`,
		"failed":    `echo '{"passed":false}'`,
		"ambiguous": `echo '{"passed":false,"untold":true}'`,
		"lost":      `exit 1`,
		"timeout":   `echo '{"passed":false,"late":true}'`,
	} {
		asked := builder(t, "deploy-"+name, script)
		job := StepJob{Check: "ship", Stage: "live", Kind: "release", Command: "publish", Commit: a.git("rev-parse", "HEAD"), RunsOn: "deploy-" + name, Secrets: []string{"KEY"}}
		res, err := p.Run(t.Context(), job.scheduled(), &bytes.Buffer{})
		wantUnknown := name != "passed" && name != "failed"
		if isUnknownStep(err) != wantUnknown || untold(err) != nil || res.Passed() != (name == "passed") {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
		data, _ := os.ReadFile(asked)
		s := string(data)
		if strings.Count(s, "\n") != 1 || !strings.Contains(s, `"kind":"step"`) || !strings.Contains(s, `"stage":"live"`) || !strings.Contains(s, `"secrets":["KEY"]`) || strings.Contains(s, testSecrets["KEY"]) {
			t.Errorf("wrong dispatch for %s", name)
		}
	}
}

func TestOnDemandWorkersAreSeparateFromConnectedCapacity(t *testing.T) {
	_, p, _ := buildsOn(t)
	builder(t, "cloud", `echo '{"passed":true}'`)
	p.destinations(&Config{Checks: map[string]Check{"fetch": {RunsOn: "cloud"}, "other": {RunsOn: "missing"}, "local": {}}})
	s := p.status()
	if len(s.Workers) != 0 || len(s.OnDemand) != 2 || s.OnDemand[0].Name != "cloud" || !s.OnDemand[0].Installed || s.OnDemand[1].Installed {
		t.Fatal(s)
	}
	one := p.dispatch(built("cloud", "c").scheduled())
	two := p.dispatch(StepJob{Check: "ship", Stage: "live", Kind: "release", RunsOn: "cloud"}.scheduled())
	active := p.status().OnDemand[0]
	if len(active.Jobs) != 2 || active.Jobs[1].Kind != "live" {
		t.Fatal(active)
	}
	two(false, errors.New("lost response"))
	one(true, nil)
	w := p.status().OnDemand[0]
	if len(w.Jobs) != 0 || len(w.Done) != 2 || !w.Done[1].Unanswered || w.Done[0].State != CheckStatePassed || len(active.Jobs) != 2 {
		t.Fatal(w)
	}
	p.destinations(&Config{})
	if len(p.status().OnDemand) > 0 {
		t.Fatal("kept retired workers")
	}
}
