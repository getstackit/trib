package engine

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the leases even on workers without a stack tool. The adapter can
// simulate someone else pushing between the initial fetch and the atomic push.
func TestHealRejectsConcurrentChanges(t *testing.T) {
	a, b := stackedOn(t, "repair")
	a.onTop("parent", "origin/main", "broken")
	a.handOver()
	b.mustTick()
	a.onTop("child", "parent", "feature")
	a.handOver()
	a.git("switch", "-q", "parent")
	base := a.git("rev-parse", "parent")
	child := a.git("rev-parse", "child")
	a.git("rm", "-q", "broken")
	a.write("fixed", "")
	a.git("commit", "-qm", "fix")
	a.write("feature", "")
	tree := a.git("write-tree")
	after := a.git("commit-tree", tree, "-p", "parent", "-m", "feature")
	a.git("restore", "--staged", "feature")
	response := fmt.Sprintf(`{"branches":[{"name":"child","before":%q,"base":%q,"after":%q}]}`, child, base, after)
	install(t, "trib-stacks-repair", adapterThat("restack", response, ""))
	reject := func(want string) {
		t.Helper()
		if err := a.HealStack(t.Context(), "main", "child", false); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %s, got %v", want, err)
		}
		if a.atRemote("refs/heads/parent") != base || a.git("rev-parse", "child") != child {
			t.Fatal("partially replaced the stack")
		}
	}
	old := a.by
	a.by = Makers{Agents: []Agent{{Name: "other", Session: "elsewhere"}}}
	reject("another author")
	a.by = old
	dir := filepath.Join(t.TempDir(), "busy")
	a.git("worktree", "add", "-q", dir, "child")
	reject("checked out")
	a.git("worktree", "remove", dir)
	install(t, "trib-stacks-repair", strings.Replace(adapterThat("restack", response, ""), "in=$(cat)", "in=$(cat)\ngit push -q origin parent:refs/heads/child --force-with-lease || exit 1", 1))
	reject("couldn't confirm the stack push")
	if a.atRemote("refs/heads/child") != a.git("rev-parse", "parent") {
		t.Fatal("overwrote concurrent change")
	}
	reject("changed on origin")
}
