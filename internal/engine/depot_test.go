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
