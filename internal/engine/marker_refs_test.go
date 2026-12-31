package engine

import (
	"slices"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

func TestNativeMarkersMatchGit(t *testing.T) {
	f := newFixture(t)
	r := f.repo
	refs, branches := protocol.RequestPrefix("main"), protocol.Branches+protocol.RequestBranchPrefix("main")
	same := func(a, b []markerRecord) bool {
		return slices.EqualFunc(a, b, func(a, b markerRecord) bool {
			if a.when.Format(time.RFC3339) != b.when.Format(time.RFC3339) {
				return false
			}
			a.when, b.when = a.when.UTC(), b.when.UTC()
			return a == b
		})
	}
	check := func(native bool) {
		t.Helper()
		want, err := r.gitMarkers("--sort=-committerdate", refs, branches)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := r.readMarkers(refs, branches); ok != native || ok && !same(got, want) {
			t.Fatalf("native = %v, got %+v, Git returned %+v", ok, got, want)
		}
		before := gitRuns(r.Dir)
		if got, err := r.requestRecords(refs, branches); err != nil || !same(got, want) {
			t.Fatalf("got %+v, %v, want %+v", got, err, want)
		}
		if n := gitRuns(r.Dir) - before; native && n != 0 {
			t.Fatalf("ran Git %d times for native markers", n)
		}
	}
	check(true)
	add := func(ref, date, title string) {
		t.Helper()
		id, err := r.commands().RunEnv(t.Context(), []string{"GIT_COMMITTER_DATE=" + date}, title+"\n\nSubmitted: 123\nTrib-Branch: topic\n", "commit-tree", "HEAD^{tree}", "-p", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		f.git("update-ref", ref, id)
	}
	add(refs+"a", "@1700000000 +0530", "Older")
	add(branches+"b", "@1700000010 -0330", "First tie")
	add(refs+"c", "@1700000010 +0000", "Second tie")
	check(true)
	add(refs+"a", "@1700000020 +0000", "Newer")
	check(true)
	add(refs+"d", "@1700000030 +0000", "Multiple\nlines")
	check(false)
	f.git("update-ref", "-d", refs+"d")
	add(refs+"e", "@1700000040 +0000", "Packed")
	f.git("repack", "-ad")
	check(true)
	f.git("replace", f.git("rev-parse", refs+"a"), "HEAD")
	check(false)
}
