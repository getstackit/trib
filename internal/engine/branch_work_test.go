package engine

import (
	"reflect"
	"testing"

	"github.com/getstackit/trib/internal/protocol"
)

func TestBranchScanSharesWalkWithWork(t *testing.T) {
	f := newFixture(t)
	base := f.git("rev-parse", "HEAD")
	head := f.more("landed")
	ref := func(branch, id string) {
		f.git("update-ref", protocol.Branches+branch, id)
	}
	ref("main", head)
	before := gitRuns(f.repo.Dir)
	if scan, err := f.repo.scanBranches("main", head); err != nil || len(scan.tips) != 0 || gitRuns(f.repo.Dir) != before {
		t.Fatal(scan, err)
	}
	ref("already", base)
	ref("topic/one", f.more("first"))
	two := f.more("second")
	ref("topic/two", two)
	ref("alias", two)
	ref(protocol.RequestBranches+"ignored", f.more("marker"))
	f.git("pack-refs", "--all")
	want, err := f.repo.tips(head)
	if err != nil {
		t.Fatal(err)
	}
	before = gitRuns(f.repo.Dir)
	scan, err := f.repo.scanBranches("main", head)
	if err != nil || len(scan.tips) != 3 || !reflect.DeepEqual(scan.tips, want) {
		t.Fatalf("got %+v, want %+v (%v)", scan.tips, want, err)
	}
	u, err := f.repo.indexTips("main", head, scan)
	if err != nil || len(u.work) != 2 || gitRuns(f.repo.Dir) != before {
		t.Fatalf("expected both commits without Git: %v, %v", u, err)
	}

	// A multiline subject still needs Git. The scan and index must
	// share that one walk, including the two existing commits.
	ref("topic/three", f.git("commit-tree", two+"^{tree}", "-p", two, "-m", "long\nsubject"))
	before = gitRuns(f.repo.Dir)
	scan, err = f.repo.scanBranches("main", head)
	if err != nil {
		t.Fatal(err)
	}
	u, err = f.repo.indexTips("main", head, scan)
	if err != nil || len(u.work) != 3 || gitRuns(f.repo.Dir)-before != 1 {
		t.Fatalf("expected one walk for all three commits: %v, %v", u, err)
	}
}
