package engine

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

func TestDepotGrantsOnlyForKeptChecks(t *testing.T) {
	t.Setenv("TRIB_DEPOT", "http://depot")
	t.Setenv("TRIB_DEPOT_PASSWORD", "worker secret should never go to the check")
	t.Setenv("TRIB_DEPOT_TOKEN", "unrelated")
	f := newSerialFixture(t)
	l := newLocal(f.repo, 1)
	l.numbers = &slotNumbers{}
	j := CheckJob{Check: "build", Commit: f.git("rev-parse", "HEAD"), Keep: true, Env: []string{"TRIB_DEPOT", "TRIB_DEPOT_PASSWORD", "TRIB_DEPOT_TOKEN"}, Command: `echo "$TRIB_DEPOT/$TRIB_DEPOT_TOKEN/$TRIB_DEPOT_PASSWORD"`}
	run := func(want string) {
		t.Helper()
		var out bytes.Buffer
		res, err := l.Run(t.Context(), j.scheduled(), &out)
		if err != nil || !res.Passed() || strings.TrimSpace(out.String()) != want {
			t.Fatalf("%+v %v %q", res, err, out.String())
		}
	}
	run("http://depot/***/")
	j.Keep = false
	run("//")
	j.Keep = true
	j.Command = `test -z "$TRIB_DEPOT" && echo clean`
	run("clean")
	j.Env = nil
	j.Command = `echo "$TRIB_DEPOT/$TRIB_DEPOT_TOKEN/$TRIB_DEPOT_PASSWORD"`
	run("//")
}

func TestDepotReportsReachStatus(t *testing.T) {
	t.Setenv("TRIB_DEPOT", "file://"+t.TempDir())
	f := newSerialFixture(t)
	l := newLocal(f.repo, 1)
	l.numbers = &slotNumbers{}
	j := CheckJob{Check: "test", Commit: f.git("rev-parse", "HEAD"), Keep: true, Env: []string{"TRIB_DEPOT"}, Command: `echo '{"result":"hit","build_ms":42}' >> "$TRIB_DEPOT_REPORT"`}
	var output bytes.Buffer
	res, err := l.Run(t.Context(), j.scheduled(), &output)
	if err != nil || !res.Passed() || len(res.Depot) != 1 {
		t.Fatalf("%+v %v %s", res, err, output.String())
	}
	e, ok := checkEvent(CheckStatus{}, CheckStatus{Name: "test", State: CheckStatePassed, Depot: res.Depot})
	recent := depotChecks([]Event{e, {Kind: CheckSkipped}})
	if !ok || len(recent) != 1 || recent[0].Builds[0].Build != 42 {
		t.Fatal(recent)
	}
}

func TestDepotWithoutLanding(t *testing.T) {
	a, b := twoMachines(t)
	report := asJSON(t, Worker{Updated: time.Now(), OnlyChecks: true})
	if err := b.repo.publish(t.Context(), protocol.Workers+"main", report, true); err != nil {
		t.Fatal(err)
	}
	events := []Event{{Kind: CheckPassed, Check: "test", Depot: []DepotActivity{{Pack: "node", Result: "hit"}}}}
	if err := newEventLog(b.repo, "main").add(t.Context(), events, nil); err != nil {
		t.Fatal(err)
	}
	s, err := a.Status(t.Context(), "main")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Queue.Worker.OnlyChecks || len(s.Depot) != 1 || s.Depot[0].Check != "test" || s.Dials != nil {
		t.Fatalf("worker=%+v depot=%v dials=%v", s.Queue.Worker, s.Depot, s.Dials)
	}
}

func TestDepotGrantConditions(t *testing.T) {
	t.Setenv("TRIB_DEPOT", "file://"+t.TempDir())
	f := newSerialFixture(t)
	l := newLocal(f.repo, 1)
	head := f.git("rev-parse", "HEAD")
	for mask := range 32 {
		l.numbers = nil
		if mask&1 != 0 {
			l.numbers = &slotNumbers{}
		}
		j := CheckJob{Commit: head, Keep: mask&2 != 0, Forget: mask&4 != 0, NoDepot: mask&8 != 0, Env: []string{"TRIB_DEPOT"}}
		if mask&16 != 0 {
			j.Secrets = []string{"PRIVATE"}
		}
		attempt := j.scheduled()
		attempt.configureDepot(l, j)
		// Only a connected worker with a kept, unrestricted job.
		want := mask == 3
		if (attempt.depotToken != "") != want || (attempt.depotAddress != "") != want {
			t.Errorf("worker/keep/forget/disabled/secrets mask %05b: want grant %t", mask, want)
		}
	}
}
