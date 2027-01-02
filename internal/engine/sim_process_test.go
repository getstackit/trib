package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Git and the external deployment live outside the watcher's process.
// They can finish even when it dies before collecting their replies.
const blockReply = `touch LOG.ready
i=0
while test ! -e LOG.release && test "$i" -lt 500; do
    sleep .02
    i=$((i+1))
done
touch LOG.done
`

func TestProcessRecovery(t *testing.T) {
	if mode := os.Getenv("TRIB_TEST_INTERRUPT"); mode != "" {
		interruptedWatcher(t, mode)
		return
	}
	a, b, prod, candidate := rolling(t, "release", "  release: |\n    echo $TRIB_PROMOTION >>LOG\n    "+strings.ReplaceAll(strings.TrimSpace(blockReply), "\n", "\n    ")+"\n")
	ctx := t.Context()
	remote := "file://" + a.git("remote", "get-url", "origin")
	old := a.git("rev-parse", candidate+"^")
	prod.running.Store(old)
	b.earlyRun("fast", "staging", "production")
	a.asks(old, candidate)
	p := &promoter{Trib: b.Trib, branch: "main"}
	b.events = asWatch(b, time.Hour)
	checkCrash(t, b.repo.fetch(ctx, "main"))
	cfg, err := b.repo.config(candidate)
	checkCrash(t, err)
	stage, err := cfg.Stage("production")
	checkCrash(t, err)
	id, ask, err := p.asked(stage.Name)
	checkCrash(t, err)
	if id == "" {
		t.Fatal("missing promotion")
	}
	initial := Promotion{Ask: ask, ID: id, Plan: candidate, State: PromotionStateDeploying, Accepted: time.Now().UTC()}
	checkCrash(t, p.report(ctx, stage, &PromotionReport{Past: []Promotion{initial}}))

	killAtBoundary(t, remote, "push", filepath.Join(t.TempDir(), "push"))
	killAtBoundary(t, remote, "recover", filepath.Join(t.TempDir(), "claim"))
	killAtBoundary(t, remote, "deploy", a.log+".steps")

	w := restartFromGit(t, remote)
	head, _, err := w.sync(ctx, "main")
	checkCrash(t, err)
	l := &lander{Trib: w, branch: "main", stage: "fast"}
	checkCrash(t, l.restoreQueue(ctx))
	checkCrash(t, l.resume(head))
	if l.report.Batch != 17 {
		t.Fatalf("lost queue after second crash: %v", l.report.Batch)
	}
	resumed := &promoter{Trib: w, branch: "main"}
	checkCrash(t, resumed.advance(ctx, cfg, head, stage))
	resumed.steps.wg.Wait()
	checkCrash(t, a.repo.fetch(ctx, "main"))
	report, err := a.repo.promotions(stage.Name)
	checkCrash(t, err)
	if !report.needsReview() || report.answer(id).Plan != candidate || strings.TrimSpace(a.stepped()) != id {
		t.Fatalf("lost or repeated deployment: %v, effects %q", report, a.stepped())
	}
}

func checkCrash(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func interruptedWatcher(t *testing.T, mode string) {
	ctx := t.Context()
	gate := os.Getenv("TRIB_TEST_GATE")
	w := restartFromGit(t, os.Getenv("TRIB_TEST_REMOTE"))
	head, _, err := w.sync(ctx, "main")
	checkCrash(t, err)
	switch mode {
	case "push":
		git, err := exec.LookPath("git")
		checkCrash(t, err)
		t.Setenv("REAL_GIT", git)
		dir := t.TempDir()
		wrapper := `#!/bin/sh
set -e
if test "$1" != push; then exec "$REAL_GIT" "$@"; fi
"$REAL_GIT" "$@"
` + strings.ReplaceAll(blockReply, "LOG", "\"$TRIB_TEST_GATE\"")
		checkCrash(t, os.WriteFile(filepath.Join(dir, "git"), []byte(wrapper), 0700))
		t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
		checkCrash(t, w.events.flush(ctx, nil, changing(nil, "queue/main", []byte("{\"batch\":17}"))...))
		t.Fatal("push returned before interruption")
	case "recover":
		l := &lander{Trib: w, branch: "main", stage: "fast"}
		checkCrash(t, l.restoreQueue(ctx))
		if l.report.Batch != 17 {
			t.Fatal("missing accepted push")
		}
		checkCrash(t, os.WriteFile(gate+".ready", nil, 0600))
	case "deploy":
		cfg, err := w.repo.config(head)
		checkCrash(t, err)
		stage, err := cfg.Stage("production")
		checkCrash(t, err)
		p := &promoter{Trib: w, branch: "main"}
		checkCrash(t, p.advance(ctx, cfg, head, stage))
		p.steps.wg.Wait()
		t.Fatal("step returned before interruption")
	default:
		t.Fatal(mode)
	}
	time.Sleep(30 * time.Second)
}

func killAtBoundary(t *testing.T, remote, mode, gate string) {
	t.Helper()
	bin, err := os.Executable()
	checkCrash(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-test.run=^TestProcessRecovery$")
	cmd.Env = append(os.Environ(), "TRIB_TEST_REMOTE="+remote, "TRIB_TEST_INTERRUPT="+mode, "TRIB_TEST_GATE="+gate, "TMPDIR="+t.TempDir())
	out, err := os.Create(gate + ".output")
	checkCrash(t, err)
	defer out.Close()
	cmd.Stdout, cmd.Stderr = out, out
	checkCrash(t, cmd.Start())
	exit := make(chan error, 1)
	go func() { exit <- cmd.Wait() }()
	for {
		if _, err := os.Stat(gate + ".ready"); err == nil {
			break
		}
		select {
		case err := <-exit:
			data, _ := os.ReadFile(out.Name())
			t.Fatalf("%s stopped before boundary: %v\n%s", mode, err, data)
		case <-time.After(10 * time.Millisecond):
		}
	}
	checkCrash(t, cmd.Process.Kill())
	if err := <-exit; err == nil || ctx.Err() != nil {
		t.Fatalf("failed to interrupt %s: %v", mode, err)
	}
	if mode != "recover" {
		checkCrash(t, os.WriteFile(gate+".release", nil, 0600))
		eventually(t, fmt.Sprintf("%s helper exited", mode), func() bool { _, err := os.Stat(gate + ".done"); return err == nil })
	}
}
