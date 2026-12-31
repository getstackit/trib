package git

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"testing"
)

func TestTransaction(t *testing.T) {
	tx := Transaction{
		Update("refs/tags/confidence/fast", "old", "next"),
		Update("refs/trib/passes/fast", "", "history"),
	}
	want := []string{"push", "--quiet", "--no-verify", "--atomic",
		"--force-with-lease=refs/tags/confidence/fast:old",
		"--force-with-lease=refs/trib/passes/fast:",
		"origin", "next:refs/tags/confidence/fast", "history:refs/trib/passes/fast"}
	if got := tx.pushArgs("origin"); !slices.Equal(got, want) {
		t.Errorf("push args = %q", got)
	}
	const input = "update refs/tags/confidence/fast next old\ncreate refs/trib/passes/fast history\n"
	if got := tx.UpdateRefInput(); got != input {
		t.Errorf("update-ref input = %q", got)
	}
}

func TestLandingPushModes(t *testing.T) {
	tx := Transaction{
		Advance("refs/heads/main", "merge"),
		Delete("refs/trib/requests/main/topic", "marker"),
		Update("refs/trib/events/main", "last", "next"),
		Overwrite("refs/trib/queue/main", "report"),
	}
	want := []string{"push", "--quiet", "--no-verify", "--atomic",
		"--force-with-lease=refs/trib/requests/main/topic:marker",
		"--force-with-lease=refs/trib/events/main:last", "origin",
		"merge:refs/heads/main", ":refs/trib/requests/main/topic",
		"next:refs/trib/events/main", "+report:refs/trib/queue/main"}
	if got := tx.pushArgs("origin"); !slices.Equal(got, want) {
		t.Errorf("push args = %q", got)
	}
}

func TestPushRequiresExplicitUpdates(t *testing.T) {
	r := Repository{Exec: func(*exec.Cmd) error { t.Fatal("ran git without a refspec"); return nil }}
	for _, tx := range []Transaction{nil, {{}}, {Advance(Branch("main"), "")}} {
		if err := r.Push(t.Context(), "origin", tx); err == nil {
			t.Fatalf("accepted invalid transaction %v", tx)
		}
	}
}

func TestPushSingleLease(t *testing.T) {
	for _, tc := range []struct {
		ref      Ref
		old, new string
	}{
		{Tag("env/prod"), "annotated-tag", "next"},
		{"refs/trib/requests/main/topic", "", "marker"},
		{"refs/trib/requests/main/topic", "marker", ""},
	} {
		tx := Transaction{Update(tc.ref, tc.old, tc.new)}
		want := []string{"push", "--quiet", "--no-verify", "--force-with-lease=" + tc.ref.String() + ":" + tc.old, "origin", tc.new + ":" + tc.ref.String()}
		if got := tx.pushArgs("origin"); !slices.Equal(got, want) {
			t.Errorf("args=%q want=%q", got, want)
		}
	}
}

func TestTransactionAbsentLeaseCannotDeleteNewRef(t *testing.T) {
	ctx := t.Context()
	r := Repository{Dir: t.TempDir()}
	if _, err := r.Run(ctx, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	id, err := r.WriteTree(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const ref Ref = "refs/trib/report"
	apply := func(update RefUpdate) error {
		_, err := r.Input(ctx, Transaction{update}.UpdateRefInput(), "update-ref", "--stdin")
		return err
	}
	absent := Delete(ref, "")
	if err := apply(absent); err != nil {
		t.Fatal(err)
	}
	if err := apply(Update(ref, "", id)); err != nil {
		t.Fatal(err)
	}
	if err := apply(absent); err == nil {
		t.Fatal("deleted a ref created after the lease")
	}
	if err := apply(Delete(ref, id)); err != nil {
		t.Fatal(err)
	}
}

func TestPushRejections(t *testing.T) {
	r := Repository{Exec: func(c *exec.Cmd) error {
		fmt.Fprintln(c.Stderr, "[rejected] topic (stale info)")
		return errors.New("push failed")
	}}
	if err := r.Push(t.Context(), "origin", Transaction{Delete(Branch("topic"), "old")}); !errors.Is(err, ErrStaleLease) {
		t.Fatal(err)
	}
	r.Exec = func(c *exec.Cmd) error {
		if slices.Contains(c.Args, "--atomic") {
			t.Fatal("atomic cleanup")
		}
		fmt.Fprint(c.Stdout, "-\t:refs/heads/a\t[deleted]\n!\t:refs/heads/b\t[remote rejected] (protected)\n")
		return errors.New("partial push")
	}
	got, err := r.DeleteRefs(t.Context(), "origin", []RefUpdate{Delete(Branch("a"), "old"), Delete(Branch("b"), "other")})
	if err == nil || len(got) != 2 || !got[0].Deleted || got[1].Refused == "" {
		t.Fatalf("%v %v", got, err)
	}
}
