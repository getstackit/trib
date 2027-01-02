package engine

import (
	"path/filepath"
	"testing"
)

func TestImpactDependentWorktree(t *testing.T) {
	a, _ := twoMachines(t)
	a.work("api", "one", "")
	a.onTop("web", "api", "two")
	a.git("switch", "api")
	path := filepath.Join(t.TempDir(), "web checkout")
	a.git("worktree", "add", "-q", path, "web")
	p, err := a.Impact(t.Context(), "main", nil)
	if err != nil || len(p.Dependents) != 1 || p.Dependents[0].Branch != "web" || p.Dependents[0].Worktree != path {
		t.Fatalf("%+v %v", p, err)
	}
}
