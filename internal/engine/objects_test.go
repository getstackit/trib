package engine

import "testing"

// Reading without git only saves time. With it off, work has to land, come back and be reported
// just the same, and nothing may be left that still reads by itself.
func TestTribWorksWithoutDirectReads(t *testing.T) {
	t.Setenv(directReads, "off")
	a, b := shareFixture(t, newSerialFixture(t))
	for _, f := range []*fixture{a, b} {
		head := f.git("rev-parse", "HEAD")
		if _, _, ok := f.repo.object(head); ok || f.repo.answers().direct {
			t.Fatal("it still reads objects by itself")
		}
		before := gitRuns(f.repo.Dir)
		if tree, err := f.repo.tree(head); err != nil || tree != f.git("rev-parse", "HEAD^{tree}") || gitRuns(f.repo.Dir) == before {
			t.Fatalf("the tree is %q, and git ran %d times (%v)", tree, gitRuns(f.repo.Dir)-before, err)
		}
	}
	a.work("good", "file", "content")
	a.handOver()
	b.mustTick()
	b.wantLanded("good")
	a.work("bad", "broken", "")
	a.handOver()
	b.mustTick()
	b.wantLanded("good")
	if q := b.request("bad"); q.State != QueueStateReturned {
		t.Errorf("bad is %+v, want it handed back", q)
	}
}
