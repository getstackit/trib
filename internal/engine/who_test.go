package engine

import "testing"

func TestWhoFindsOriginalLanding(t *testing.T) {
	a, b := twoMachines(t)
	a.work("feature", "one", "")
	first := a.git("rev-parse", "HEAD")
	a.write("two", "")
	a.recordStaged("second")
	tip := a.git("rev-parse", "HEAD")
	a.by = Makers{Agents: []Agent{{Name: "agent", Session: "s1"}}}
	before, err := a.Who(t.Context(), "main", first)
	if err != nil || before.State != "off-target" {
		t.Fatal(before, err)
	}
	a.handOver()
	b.mustTick()
	merge := a.remoteMain()
	a.work("later", "three", "")
	a.handOver()
	b.mustTick()
	for _, rev := range []string{first, tip, merge} {
		got, err := a.Who(t.Context(), "main", rev)
		if err != nil || got.Landing == nil || got.Landing.Commit != merge || got.Landing.Branch != "feature" || got.Landing.ID == "" || string(got.Landing.Request) != tip || len(got.Contributors.Agents) == 0 || got.Contributors.Agents[0].Session != "s1" {
			t.Fatalf("%s: %+v %v", rev, got, err)
		}
	}
	external, err := a.Who(t.Context(), "main", merge+"^1")
	if err != nil || external.State != "unrecorded" {
		t.Fatal(external, err)
	}
}
