package engine

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPackWorkerOptions(t *testing.T) {
	c := plannedCheck{Run: "go test ./...", Packs: []string{"go"}, Depot: new(false)}
	j := c.jobFor("test")
	j.Keep = true
	w := SentJob{Job: j.scheduled().wire()}
	got, ok := w.execution().check()
	if !ok || !got.NoDepot || !slices.Equal(got.Packs, j.Packs) {
		t.Fatal(got)
	}
	got.NoDepot = false
	if executionOf(got) == executionOf(j) {
		t.Fatal("shared across opt-out")
	}
	f := newSerialFixture(t)
	l := newLocal(f.repo, 1)
	l.numbers = &slotNumbers{}
	j.Commit = f.git("rev-parse", "HEAD")
	j.Env = []string{"TRIB_DEPOT"}
	t.Setenv("TRIB_DEPOT", "file://"+t.TempDir())
	attempt := j.scheduled()
	attempt.configureDepot(l, j)
	if attempt.depotToken != "" {
		t.Fatal("issued a grant despite opt-out")
	}
}

func TestIncrementalWorkerHandoff(t *testing.T) {
	p := newPool(Repo{}, testPassword, io.Discard)
	j := CheckJob{Check: "compile", Keep: true, Command: "node app.js"}
	take := func(commit, want string) attemptID {
		t.Helper()
		j.Commit = commit
		task := &task{job: j.scheduled(), ctx: t.Context(), ended: make(chan outcome, 1)}
		p.locked(func() { p.put(task) })
		sent, ok := p.assignment(t.Context(), Offer{Name: "worker-" + commit, Take: map[string]int{Other: 1}, Most: 1})
		if !ok {
			t.Fatal("no job")
		}
		check, _ := sent.execution().check()
		if check.previous != want {
			t.Fatalf("%s previous %q, want %q", commit, check.previous, want)
		}
		id := attemptID(sent.ID)
		_, stop := p.beginReport(id)
		if stop == nil {
			t.Fatal("report refused")
		}
		t.Cleanup(stop)
		return id
	}
	done := func(id attemptID, passed bool, activity DepotActivity) {
		p.report(id, jobFinished{result: Result{outcome: outcomeOf(passed), Depot: []DepotActivity{activity}}})
	}
	snapshot := DepotActivity{Incremental: true, Pack: "node", Result: "miss"}
	done(take("a", ""), true, snapshot)
	done(take("local", "a"), true, DepotActivity{Pack: "node", Incremental: true, Local: true, Result: "hit"})
	done(take("b", "a"), false, snapshot)
	done(take("c", "a"), true, DepotActivity{Pack: "node", Result: "hit"})
	done(take("d", "a"), true, DepotActivity{Pack: "node", Incremental: true, Result: "fallback"})
	late := take("e", "a")
	p.locked(func() { delete(p.seeds, j.Check); p.since[j.Check] = "reset" })
	done(late, true, snapshot)
	done(take("f", ""), true, snapshot)
	j.NoDepot = true
	done(take("g", ""), true, snapshot)
	j.NoDepot = false
	done(take("h", "f"), true, snapshot)
}

func TestIncrementalGrants(t *testing.T) {
	f := newSerialFixture(t)
	l := newLocal(f.repo, 1)
	l.numbers = &slotNumbers{}
	l.packRunner = "runner"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "trib-pack-example"), []byte("#!/bin/sh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("TRIB_DEPOT", "file://"+t.TempDir())
	j := CheckJob{Check: "build", Keep: true, Command: "compile", Packs: []string{"example"}, Commit: f.git("rev-parse", "HEAD")}
	grants := func(j CheckJob) Job { a := j.scheduled(); a.configureDepot(l, j); return a }
	first := grants(j)
	if first.blobToken == "" || first.blobToken == first.packToken || first.packToken == "" || first.previousToken != "" || first.packToken == first.depotToken {
		t.Fatal("missing or overlapping grant")
	}
	j.previous = j.Commit
	f.write("change", "next")
	f.commit("update")
	j.Commit = f.git("rev-parse", "HEAD")
	next := grants(j)
	if next.blobToken != first.blobToken || next.previousToken != first.packToken || next.packToken == first.packToken {
		t.Fatal("no handoff")
	}
	for _, change := range []func(*CheckJob){
		func(j *CheckJob) { j.Since = "forgotten" },
		func(j *CheckJob) { j.Command = "another" },
		func(j *CheckJob) { j.Check = "other" },
		func(j *CheckJob) { j.Env = []string{"TRIB_DEPOT"} },
		func(j *CheckJob) { j.Secrets = []string{"PRIVATE"} },
		func(j *CheckJob) { j.Keep = false },
		func(j *CheckJob) { j.NoDepot = true },
		func(j *CheckJob) { j.Forget = true },
		func(j *CheckJob) { l.project = "other" },
	} {
		k := j
		change(&k)
		if other := grants(k); other.previousToken == first.packToken || other.blobToken == first.blobToken {
			t.Fatal("crossed cache boundary")
		}
	}
}
