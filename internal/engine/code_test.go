package engine

import (
	"strings"
	"testing"
)

func TestCodeOfACommitAndOfWork(t *testing.T) {
	a, _ := twoMachines(t)
	first := a.git("rev-list", "--max-parents=0", "origin/main")
	a.git("switch", "-q", "main")
	a.write("cart.go", "package cart\n")
	a.git("add", ".")
	a.git("commit", "-q", "-m", "Add a cart")
	a.git("push", "-q", "origin", "main")
	landed := a.git("rev-parse", "HEAD")
	a.git("switch", "-q", "-c", "work/total")
	a.write("cart.go", "package cart\n\nvar total int\n")
	a.git("commit", "-q", "-am", "Add a total")
	a.git("push", "-q", "origin", "work/total")
	tip := a.git("rev-parse", "HEAD")
	a.git("switch", "-q", "-c", "work/tax")
	a.write("tax.go", "package cart\n")
	a.git("add", ".")
	a.git("commit", "-q", "-m", "Add a tax")
	a.git("push", "-q", "origin", "work/tax")
	above := a.git("rev-parse", "HEAD")

	for name, want := range map[string]Code{
		landed:      {From: a.git("rev-parse", landed+"^"), To: landed, Title: "Add a cart", Diff: "+package cart"},
		landed[:12]: {From: a.git("rev-parse", landed+"^"), To: landed, Title: "Add a cart", Diff: "+package cart"},
		first:       {To: first, Title: a.git("show", "-s", "--format=%s", first), Diff: "--- /dev/null"},
		// The work counts from where it left the target.
		"work/total": {From: landed, To: tip, Title: "Add a total", Branch: "work/total", Diff: "+var total int"},
		// What builds on other work counts from that.
		"work/total..work/tax": {From: tip, To: above, Title: "Add a tax", Branch: "work/tax", Diff: "+++ b/tax.go"},
		landed + ".." + tip:    {From: landed, To: tip, Title: "Add a total", Range: true, Diff: "+var total int"},
		landed + ".." + landed: {From: landed, To: landed, Title: "Add a cart", Range: true},
	} {
		got, err := a.Code(t.Context(), "main", name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.Contains(got.Diff, want.Diff) || want.Diff == "" && got.Diff != "" {
			t.Errorf("%s: the diff is %q, want %q in it", name, got.Diff, want.Diff)
		}
		if got.Author == "" || got.Time.IsZero() {
			t.Errorf("%s: by %q at %s", name, got.Author, got.Time)
		}
		got.Diff, got.Author, got.Time, want.Diff = "", "", want.Time, ""
		if *got != want {
			t.Errorf("%s:\n got %+v\nwant %+v", name, *got, want)
		}
	}

	if got, err := a.CodeFile(t.Context(), "main", tip, "cart.go"); err != nil || got != "package cart\n\nvar total int\n" {
		t.Errorf("the file is %q, %v", got, err)
	}
	if got, err := a.CodeFile(t.Context(), "main", tip, "none.go"); err == nil {
		t.Errorf("a file that isn't there is %q", got)
	}

	// What somebody took back is still in the clone, but isn't for everybody who sees the page.
	a.write("cart.go", "package cart\n\nvar secret int\n")
	a.git("commit", "-q", "-am", "Add a secret")
	gone := a.git("rev-parse", "HEAD")
	for _, name := range []string{gone, landed + ".." + gone, gone + ".." + landed, "none", "--output=x", "..", "work/total..none", "work/tax~1", "HEAD"} {
		if got, err := a.Code(t.Context(), "main", name); err == nil {
			t.Errorf("%s: got %+v", name, got)
		}
	}
	if got, err := a.CodeFile(t.Context(), "main", gone, "cart.go"); err == nil {
		t.Errorf("the file of a commit on no branch is %q", got)
	}
}

// A person's own settings for git must not change what the page has to read.
func TestCodeIgnoresSettingsForDiffs(t *testing.T) {
	a, _ := twoMachines(t)
	a.git("config", "diff.noprefix", "true")
	a.git("config", "color.ui", "always")
	a.git("config", "diff.context", "0")
	got, err := a.Code(t.Context(), "main", a.git("rev-list", "--max-parents=0", "origin/main"))
	if err != nil || !strings.HasPrefix(got.Diff, "diff --git a/") {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestALongDiffEndsAfterAWholeFile(t *testing.T) {
	const one, two = "diff --git a/a b/a\n@@ -1 +1 @@\n-a\n+b\n@@ -9 +9 @@\n-c\n+d\n", "diff --git a/b b/b\n@@ -1 +1 @@\n-a\n+b\n"
	for _, c := range []struct {
		most int
		want string
		cut  bool
	}{{1000, one + two, false}, {len(one) + 20, one, true}, {len(one) - 2, one[:strings.Index(one, "@@ -9")], true}, {10, "", true}} {
		if got, cut := cutDiff(one+two, c.most); got != c.want || cut != c.cut {
			t.Errorf("at most %d: got %q, %v, want %q", c.most, got, cut, c.want)
		}
	}
}

func TestCodeShowsApprovalFilesFirst(t *testing.T) {
	a, _ := twoMachines(t)
	a.write("old name", "old\n")
	a.recordStaged("before")
	a.git("push", "-q", "origin", "main")
	a.branchOff("work", "origin/main")
	a.git("mv", "old name", "renamed")
	a.write("a", "ordinary")
	a.write("z", "protected")
	a.recordStaged("work")
	a.git("push", "-q", "origin", "work")
	tip := a.git("rev-parse", "work")
	q := &Queue{Requests: []Request{{Branch: "work", SHA: tip, State: QueueStateHeld, Reason: ReasonNeedsApproval,
		Risk: &Risk{Approval: "requires approval", ApprovalFiles: []string{"old name", "z"}}}}}
	got, err := a.CodeInQueue(t.Context(), "main", "work", q)
	if err != nil {
		t.Fatal(err)
	}
	if got.Approval == nil || !strings.HasPrefix(got.Diff, "diff --git a/old name b/renamed") ||
		!strings.Contains(got.Diff, "diff --git a/z b/z") || strings.Index(got.Diff, "diff --git a/a b/a") < strings.Index(got.Diff, "diff --git a/z b/z") || strings.Contains(got.Diff, "\x00") {
		t.Fatalf("missing or misplaced approvals: %+v", got)
	}
	q.Requests[0].SHA = "stale"
	if q.codeApproval(got) != nil {
		t.Fatal("stale approval on changed tip")
	}
	q.Requests[0].SHA = tip
	q.Requests[0].State = QueueStateChecking
	if q.codeApproval(got) != nil {
		t.Fatal("approval on work already checking")
	}
}
