package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
)

func TestRestackIsIsolated(t *testing.T) {
	if _, err := exec.LookPath(executable); err != nil {
		t.Skip("needs Stackit")
	}
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	run := func(program string, args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), program, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", program, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		run("git", "add", path)
		run("git", "commit", "-qm", content)
	}
	run("git", "init", "-q", "-b", "main")
	run("git", "config", "user.name", "Ann")
	run("git", "config", "user.email", "ann@example.com")
	commit("a", "base")
	run(executable, "init", "--trunk", "main", "--no-interactive")
	for _, name := range []string{"parent", "middle", "topic/top"} {
		run(executable, "create", name, "--no-interactive")
		commit(strings.TrimPrefix(name, "topic/"), name)
	}
	run("git", "switch", "-q", "parent")
	commit("a", "change")
	branch := func() adapter.RestackRequest {
		return adapter.RestackRequest{Parent: "parent", Commit: run("git", "rev-parse", "HEAD"), Top: "topic/top"}
	}
	refs := func() string { return run("git", "for-each-ref") }
	original := refs()
	answer, err := restack(t.Context(), branch())
	if err != nil {
		t.Fatal(err)
	}
	if refs() != original || len(answer.Branches) != 2 {
		t.Fatalf("changed stack or wrong branches: %+v", answer)
	}
	top := answer.Branches[1]
	if top.Name != "topic/top" || run("git", "rev-parse", top.After+"^^") != branch().Commit || run("git", "show", top.After+":top") != "topic/top" {
		t.Fatalf("lost work: %+v", top)
	}
	run("git", "cat-file", "blob", top.New)
	commit("top", "conflict")
	original = refs()
	if _, err := restack(t.Context(), branch()); err == nil || refs() != original {
		t.Fatalf("conflict moved refs or went unnoticed: %v", err)
	}
	run(executable, "freeze", "middle", "--no-interactive")
	if _, err := restack(t.Context(), branch()); err == nil || !strings.Contains(err.Error(), "frozen") {
		t.Fatalf("ignored freeze: %v", err)
	}
}
