package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedWatcher(t *testing.T) {
	g := newGuarded(t, "")
	g.git(g.dir, "push", "-q", "origin", "main")
	g.write(filepath.Join(g.dir, "main.go"), "staged")
	g.git(g.dir, "add", "main.go")
	g.write(filepath.Join(g.dir, "main.go"), "unstaged")
	before := g.git(g.dir, "diff", "HEAD") + g.git(g.dir, "diff", "--cached")
	path, lock, err := managedWatcher(t.Context(), g.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	g.git(path, "fetch", "origin", "main")
	if g.git(path, "rev-parse", "origin/main") != g.git(g.dir, "rev-parse", "HEAD") {
		t.Fatal("wrong main")
	}
	other := filepath.Join(filepath.Dir(g.dir), "other")
	g.git(g.dir, "worktree", "add", "--detach", other)
	if _, _, err := managedWatcher(t.Context(), other); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatal(err)
	}
	lock.Close()
	again, second, err := managedWatcher(t.Context(), other)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
	if again != path || before != g.git(g.dir, "diff", "HEAD")+g.git(g.dir, "diff", "--cached") {
		t.Fatal("changed repository")
	}
	g.git(g.dir, "remote", "set-url", "origin", "../elsewhere")
	if _, _, err := managedWatcher(t.Context(), g.dir); err == nil {
		t.Fatal("reused watcher for different origin")
	}
}
