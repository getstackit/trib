package engine

import (
	"errors"
	"strings"
	"testing"
)

// landAlone hands over the current branch as somebody does who hasn't thought of what is below.
func (f *fixture) landAlone(below bool) error {
	f.t.Helper()
	return f.Land(f.t.Context(), "main", LandOptions{Below: below, Wait: WaitOptions{NoWait: true}})
}

func (f *fixture) wantBelow(names string) {
	f.t.Helper()
	f.out.Reset()
	if err := f.landAlone(false); !errors.Is(err, ErrBelow) || !strings.Contains(f.out.String(), "main would also get "+names+", which") {
		f.t.Fatalf("err = %v, said\n%s", err, f.out)
	}
	if q := f.queued(); len(q.Requests) != 0 {
		f.t.Fatalf("it was handed over: %+v", q.Requests)
	}
}

func TestLandStopsAboveWorkThatIsNotHandedOver(t *testing.T) {
	a, b := twoMachines(t)
	a.onTop("one", "origin/main", "1")
	a.branchOff("two", "one") // nobody pushed this one
	a.write("2", "")
	a.recordStaged("add 2")
	a.onTop("three", "two", "3")
	a.wantBelow("one and two")

	// From the bottom up, nothing stops it.
	a.git("switch", "-q", "one")
	if err := a.landAlone(false); err != nil {
		t.Fatal(err)
	}
	a.git("switch", "-q", "two")
	if err := a.landAlone(false); err != nil {
		t.Fatalf("it stopped above work that is in line: %v\n%s", err, a.out)
	}
	a.git("switch", "-q", "three")
	if err := a.landAlone(false); err != nil {
		t.Fatalf("it stopped above work that is in line: %v\n%s", err, a.out)
	}
	b.mustTick()
	a.wantLanded("one two three")
}

func TestLandTakesWhatIsBelowIfAsked(t *testing.T) {
	a, b := twoMachines(t)
	a.onTop("one", "origin/main", "1")
	a.onTop("two", "one", "2")
	a.wantBelow("one")
	if err := a.landAlone(true); err != nil {
		t.Fatal(err)
	}
	// More on top of it goes without asking again, since the branch below is in line with it.
	a.write("more", "")
	a.recordStaged("add more")
	if err := a.landAlone(false); err != nil {
		t.Fatalf("it asked again: %v\n%s", err, a.out)
	}
	b.mustTick()
	a.git("fetch", "-q", "origin")
	a.git("cat-file", "-e", "origin/main:1")
	a.git("cat-file", "-e", "origin/main:2")
}

func TestLandStopsAboveWorkThatWentOn(t *testing.T) {
	a, _ := twoMachines(t)
	a.onTop("one", "origin/main", "1")
	if err := a.landAlone(false); err != nil {
		t.Fatal(err)
	}
	a.write("unfinished", "")
	a.recordStaged("add unfinished")
	a.onTop("two", "one", "2")
	if err := a.landAlone(false); !errors.Is(err, ErrBelow) {
		t.Fatalf("err = %v, said\n%s", err, a.out)
	}
}

// Other names for the same work, what has landed and a mere announcement hold nothing up.
func TestLandGoesOnWithNothingBelow(t *testing.T) {
	a, b := twoMachines(t)
	a.onTop("landed", "origin/main", "1")
	if err := a.landAlone(false); err != nil {
		t.Fatal(err)
	}
	b.mustTick()
	a.onTop("work", "landed", "2")
	a.git("branch", "copy")
	a.git("commit", "-q", "--allow-empty", "-m", "Say what it is\n\n"+startTrailer+": work")
	if err := a.landAlone(false); err != nil {
		t.Fatalf("%v\n%s", err, a.out)
	}
}
