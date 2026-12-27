package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// began returns the different times that the check got since the last call.
func (f *fixture) began(runs int) []string {
	f.t.Helper()
	times := strings.Fields(f.logged())
	if len(times) != runs {
		f.t.Fatalf("%d runs, not %d: %v\n%s", len(times), runs, times, f.out)
	}
	for _, at := range times {
		if _, err := time.Parse(time.RFC3339, at); err != nil || !strings.HasSuffix(at, "Z") {
			f.t.Fatalf("a check got %q as its time: %v", at, err)
		}
	}
	return slices.Compact(times)
}

// The runs take longer than a second in all, which is as exact as the times are.
func TestTriesHaveOneTime(t *testing.T) {
	f := newFixture(t)
	f.checking("echo $TRIB_BEGAN >>LOG; sleep 0.3; test ! -e broken")
	f.git("commit", "-q", "-m", "the check")
	f.write("broken", "")
	f.refused("bad")
	if times := f.began(5); len(times) != 1 { // two, one without the change, and two more
		t.Errorf("the tries got the times %v", times)
	}
}

func TestAFixHasToPassWhatFailed(t *testing.T) {
	f := newFixture(t)
	f.check("echo $TRIB_BEGAN >>LOG; test ! -e broken")
	if err := f.run(); err != nil {
		t.Fatal(err)
	}
	f.logged()
	f.more("a")
	f.more("broken")
	if err := f.run(); !errors.Is(err, ErrChecksFailed) {
		t.Fatal(err)
	}
	f.searches.wg.Wait()
	failed := slices.Compact(strings.Fields(f.logged()))
	if len(failed) != 1 {
		t.Fatalf("the search used the times %v", failed)
	}
	time.Sleep(1100 * time.Millisecond)
	f.git("rm", "-q", "broken")
	f.commit("fix")
	if err := f.run(); err != nil {
		t.Fatal(err)
	}
	if fixed := f.began(1); fixed[0] != failed[0] {
		t.Errorf("the fix was checked at %s, and the failure at %s", fixed, failed)
	}
	f.more("b")
	if err := f.run(); err != nil {
		t.Fatal(err)
	}
	if later := f.began(1); later[0] == failed[0] {
		t.Errorf("it still has the time %s after it passed", later)
	}
}
