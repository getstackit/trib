package engine

import (
	"testing"

	"github.com/getstackit/trib/internal/protocol"
)

func TestAnnouncementBesideBranch(t *testing.T) {
	for _, prefix := range []string{protocol.Announcements, "refs/heads/" + protocol.AnnouncementBranches} {
		t.Run(prefix, func(t *testing.T) {
			a, b := twoMachines(t)
			a.git("switch", "-qc", "fix/work")
			ref := prefix + "fix/work"
			marker := a.git("commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "Make it work\n\nTrib-Start: fix/work")
			a.git("push", "-q", "origin", "HEAD", marker+":"+ref)
			b.wantBranches("fix/work: Make it work, 0 commits")
			a.add("file")
			b.wantBranches("fix/work: Make it work, 1 commit")
			drop := a.git("commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "Make it work\n\nTrib-Drop: fix/work\nTrib-Began: 2026-01-01T00:00:00Z")
			a.git("push", "-q", "origin", "+"+drop+":"+ref)
			b.wantBranches()
			a.add("more")
			b.wantBranches("fix/work: Make it work, 2 commits")
			a.git("push", "-q", "origin", ":fix/work")
			b.wantBranches()
		})
	}
}

func TestClearedNoticeAfterLandingIsNotADrop(t *testing.T) {
	a, b := twoMachines(t)
	a.git("switch", "-qc", "fix/work")
	ref := "refs/heads/" + protocol.AnnouncementBranches + "fix/work"
	hide := func() {
		marker := a.git("commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "Work\n\nTrib-Drop: fix/work")
		a.git("push", "-q", "origin", "HEAD", "+"+marker+":"+ref)
	}
	hide()
	check := func(want bool) {
		t.Helper()
		b.wantBranches()
		o := observer{Trib: b.Trib, branch: "main"}
		events, err := o.changed(nil, nil, nil, "origin/main", false)
		if err != nil || (len(events) == 1 && events[0].Kind == WorkDropped) != want || !want && len(events) > 0 {
			t.Fatalf("want drop %v, got %v, %v", want, events, err)
		}
	}
	check(false)
	a.add("file")
	hide()
	check(true)
}
