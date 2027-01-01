package engine

import (
	"bytes"
	"strings"
	"testing"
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
