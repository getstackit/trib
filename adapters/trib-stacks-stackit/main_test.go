package main

import (
	"context"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
)

func TestStacks(t *testing.T) {
	remote := t.TempDir()
	run := func(dir, input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run(remote, "", "init", "-q", "--bare")
	for name, data := range map[string]string{
		"api":        `{"parentBranchName": "main", "parentBranchRevision": "abc", "prInfo": {"number": 1, "state": "OPEN"}, "branchType": "user", "scope":"checkout"}`,
		"ann/ui":     `{"parentBranchName": "api", "prInfo": null}`,
		"anchor":     `{"parentBranchName": "main", "branchType": "worktree-anchor"}`,
		"in-tree":    `{"parentBranchName": "anchor", "lockReason": "user"}`,
		"merged":     `{"parentBranchName": "api", "prInfo": {"state": "MERGED"}, "scope":"clear"}`,
		"on-merged":  `{"parentBranchName": "merged", "lockReason": "draining"}`,
		"unasked":    `{"parentBranchName": "main"}`,
		"round":      `{"parentBranchName": "round", "prInfo": {"state": "MERGED"}}`,
		"parentless": `{}`,
	} {
		run(remote, "", "update-ref", remoteRefs+name, run(remote, data, "hash-object", "-w", "--stdin"))
	}
	clone := t.TempDir()
	run(clone, "", "init", "-q")
	run(clone, "", "remote", "add", "origin", remote)
	// Someone who uses stackit here has their own metadata, which has to stay.
	mine := run(clone, `{"parentBranchName": "mine","scope":"unpublished","prInfo":{"state":"OPEN","number":9}}`, "hash-object", "-w", "--stdin")
	run(clone, "", "update-ref", remoteRefs+"api", mine)
	t.Chdir(clone)

	got, err := stacks(context.Background(), adapter.StacksRequest{Remote: "origin", Target: "main",
		Branches: []string{"ann/ui", "api", "in-tree", "on-merged", "parentless", "round", "unknown"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []adapter.StackedBranch{{Name: "ann/ui", On: "api", Scope: "checkout"}, {Name: "api", On: "main", Scope: "checkout"}, {Name: "in-tree", On: "main", Locked: "it is locked in Stackit. Run stackit unlock on in-tree"},
		{Name: "on-merged", On: "api"}, {Name: "round", On: "round"}}
	if !reflect.DeepEqual(got.Branches, want) {
		t.Errorf("got %+v, want %+v", got.Branches, want)
	}
	local, err := stacks(t.Context(), adapter.StacksRequest{Ask: "local-stacks", Branches: []string{"api"}})
	if err != nil || len(local.Branches) != 1 || local.Branches[0].Scope != "unpublished" || local.Branches[0].Pull != 9 || local.Branches[0].On != "mine" {
		t.Fatalf("%+v %v", local, err)
	}
	if now := run(clone, "", "rev-parse", remoteRefs+"api"); now != mine {
		t.Error("changed the metadata of whoever uses stackit in this clone")
	}
}
