package engine

import (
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
