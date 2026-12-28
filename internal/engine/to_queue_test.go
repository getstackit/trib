package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/protocol"
)

func (f *fixture) branchNext(name string) string {
	f.t.Helper()
	for _, b := range f.queued().Branches {
		if b.Name == name {
			return b.Next
		}
	}
	f.t.Fatalf("no branch %s", name)
	return ""
}

func TestApprovedWorkSaysHowToQueueIt(t *testing.T) {
	a, b := withForge(t, "")
	a.onTop("base", "origin/main", "one")
	a.onTop("work", "base", "two")
	tip := a.git("rev-parse", "HEAD")
	for _, tc := range []struct {
		name string
		pull adapter.Pull
		want string
	}{
		{"not approved", adapter.Pull{}, ""},
		{"by hand", adapter.Pull{Reviews: approved(tip)}, "approval alone doesn't do that here. Run trib land on work."},
		{"bottom of a stack", adapter.Pull{Reviews: approved(tip), Stacked: true}, "It isn't queued. Run trib land on work, or trib land --stack"},
		{"in a stack", adapter.Pull{Reviews: approved(tip), Stacked: true, Into: "base"}, "It isn't queued. Run trib land --stack from the top"},
		{"in a stack, by itself", adapter.Pull{Reviews: approved(tip), Stacked: true, Into: "base", Submit: true}, "The watcher leaves pull requests in a stack to you. Run trib land --stack"},
		{"on other work", adapter.Pull{Reviews: approved(tip), Into: "base"}, "Once that has landed, change its base to main and run trib land on work."},
		{"on other work, by itself", adapter.Pull{Reviews: approved(tip), Into: "base", Submit: true}, "change its base to main and the watcher queues it."},
		{"into another branch", adapter.Pull{Reviews: approved(tip), Into: "release"}, "To land it on main, change its base and run trib land on work."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.pull.Branch, tc.pull.Head = "work", tip
			b.pulls(tc.pull)
			b.mustTick()
			if got := a.branchNext("work"); !strings.Contains(got, tc.want) || (tc.want == "") != (got == "") {
				t.Errorf("next = %q, want %q", got, tc.want)
			}
			if n := len(a.queued().Requests); n > 0 {
				t.Errorf("%d queued", n)
			}
		})
	}
	// Queued work on top takes it along.
	b.pulls(adapter.Pull{Branch: "base", Head: a.git("rev-parse", "base"), Reviews: approved(a.git("rev-parse", "base"))})
	b.mustTick()
	a.handOverBranch("work")
	if got := a.branchNext("base"); got != "It lands with work, which is queued and includes it." {
		t.Errorf("next = %q", got)
	}
}

func TestApprovedWorkSaysWhatKeepsTheWatcherFromQueueingIt(t *testing.T) {
	a, b := withForge(t, "")
	worker := func(updated time.Time) {
		t.Helper()
		if err := b.repo.publish(t.Context(), protocol.Workers+"main", asJSON(t, Worker{Updated: updated, Capabilities: []string{pausing}}), true); err != nil {
			t.Fatal(err)
		}
	}
	want := func(want string) {
		t.Helper()
		if got := a.branchNext("work"); !strings.Contains(got, want) {
			t.Errorf("next = %q, want %q", got, want)
		}
	}
	a.onTop("work", "origin/main", "one")
	tip := a.git("rev-parse", "HEAD")
	worker(time.Now())
	a.pause(PauseOptions{New: true, By: "ann", Why: "a release"})
	b.pulls(adapter.Pull{Branch: "work", Head: tip, Submit: true, Reviews: approved(tip)})
	b.mustTick()
	want("after trib resume")
	a.resume(PauseOptions{New: true, By: "ann"})
	want("isn't queued yet. The watcher does that by itself.")
	worker(time.Now().Add(-2 * quietAfter))
	want("the watcher isn't running")
	worker(time.Now())

	// The work landed, was reverted, and goes on without what that took out.
	a.git("switch", "-q", "--detach", "origin/main")
	a.git("merge", "-q", "--no-ff", "-m", "land it", tip)
	a.git("commit", "-q", "--allow-empty", "-m", "take it out\n\n"+revertTrailer+": "+a.git("rev-parse", "HEAD"))
	a.git("push", "-q", "origin", "HEAD:main")
	a.git("switch", "-q", "work")
	a.write("two", "")
	a.recordStaged("add two")
	a.git("push", "-q", "origin", "work")
	tip = a.git("rev-parse", "HEAD")
	b.pulls(adapter.Pull{Branch: "work", Head: tip, Submit: true, Reviews: approved(tip)})
	b.mustTick()
	if n := len(a.queued().Requests); n > 0 {
		t.Fatalf("%d queued", n)
	}
	want("was taken out again. Run trib land on work")
}
