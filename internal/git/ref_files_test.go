package git

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRefFilesLinkedWorktree(t *testing.T) {
	repo := Repository{Dir: t.TempDir()}
	run := func(args ...string) string {
		t.Helper()
		out, err := repo.Run(t.Context(), args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	commit := func() string {
		run("-c", "user.name=Tester", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "test")
		return run("rev-parse", "HEAD")
	}
	run("init", "-qb", "main")
	first := commit()
	run("tag", "old")
	run("pack-refs", "--all")
	second := commit()
	other := filepath.Join(t.TempDir(), "other")
	run("worktree", "add", "-q", "--detach", other, first)
	dirs, ok := (Repository{Dir: other}).Directories(t.Context())
	if !ok || dirs.Worktree == dirs.Common {
		t.Fatalf("linked directories = %+v, %v", dirs, ok)
	}
	if ref, id := dirs.ResolveRef("HEAD"); ref != "HEAD" || id != first {
		t.Fatalf("detached HEAD = %q, %q", ref, id)
	}
	all, ok := dirs.ReadRefs()
	if !ok || all["HEAD"] != first {
		t.Fatalf("linked HEAD = %v, %v", all, ok)
	}
	for name, want := range map[Ref]string{"refs/heads/main": second, "refs/tags/old": first, "refs/heads/missing": ""} {
		if got, ok := dirs.ReadRef(name); !ok || got != want || all[name.String()] != want {
			t.Errorf("%s single = %q, %v, snapshot = %q, want %q", name, got, ok, all[name.String()], want)
		}
	}
}

func TestRefFilesFallback(t *testing.T) {
	root := t.TempDir()
	dirs := Directories{Worktree: root, Common: root}
	if err := os.Mkdir(filepath.Join(root, "refs"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("refs/tmp.lock", "in progress")
	write("refs/alias", "ref: refs/target")
	if _, ok := dirs.ReadRefs(); !ok {
		t.Fatal("expected snapshot with symbolic ref and lock")
	}
	for _, ref := range []Ref{"refs/alias", "refs/../config", "HEAD"} {
		if _, ok := dirs.ReadRef(ref); ok {
			t.Errorf("expected fallback for %q", ref)
		}
	}
	write("HEAD", "ref: refs/target")
	id := strings.Repeat("b", 40)
	write("packed-refs", id+" refs/target")
	write("refs/alias", "invalid")
	for _, name := range []string{"HEAD", "refs/target"} {
		if ref, got := dirs.ResolveRef(name); ref != "refs/target" || got != id {
			t.Errorf("resolve %s = %q, %q", name, ref, got)
		}
	}
	if _, ok := dirs.ReadRefs(); ok {
		t.Fatal("accepted invalid loose ref")
	}
	write("refs/alias", strings.Repeat("a", 64))
	if _, ok := dirs.ReadRefs(); !ok {
		t.Fatal("rejected SHA-256 ref")
	}
	write("reftable", "")
	if _, ok := dirs.ReadRefs(); ok {
		t.Fatal("accepted reftable")
	}
	if _, ok := dirs.ReadRef("refs/alias"); ok {
		t.Fatal("accepted loose ref in reftable repo")
	}
}

func TestReadRefsFromRelativeCommonDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("repo/refs/heads/team", 0755); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 40)
	if err := os.WriteFile("repo/refs/heads/team/main", []byte(id+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dirs := Directories{Common: "./repo/refs/../", Worktree: "repo"}
	for _, under := range [][]string{nil, {"refs/heads/team/"}} {
		if refs, ok := dirs.ReadRefs(under...); !ok || len(refs) != 1 || refs["refs/heads/team/main"] != id {
			t.Fatalf("read under %q: %v, %v", under, refs, ok)
		}
	}
}

func TestListRefsSkipsUnrelatedFiles(t *testing.T) {
	root := t.TempDir()
	dirs := Directories{Worktree: root, Common: root}
	id, old := strings.Repeat("a", 40), strings.Repeat("b", 40)
	write := func(name, value string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("packed-refs", old+" refs/heads/main\n"+old+" refs/tags/v1")
	write("refs/heads/main", id)
	write("refs/heads-old/bad", "invalid")
	want := id + " refs/heads/main\n" + old + " refs/tags/v1\n"
	if got, ok := dirs.ListRefs("refs/heads/", "refs/tags/v1"); !ok || got != want {
		t.Fatalf("list = %q, %v, want %q", got, ok, want)
	}
	write("refs/remotes/origin/HEAD", "ref: refs/remotes/origin/main")
	write("refs/remotes/origin/main", id)
	if got, ok := dirs.ReadRefs("refs/remotes/origin/"); !ok || got.ID("refs/remotes/origin/HEAD") != id {
		t.Fatalf("symbolic ref inside prefix: %v, %v", got, ok)
	}
	write("refs/heads-old/bad", id)
	write("refs/remotes/origin/HEAD", "ref: refs/heads/main")
	if got, ok := dirs.ListRefs("refs/remotes/origin/HEAD"); !ok || got != id+" refs/remotes/origin/HEAD\n" {
		t.Fatalf("symbolic list = %q, %v", got, ok)
	}
}

func TestReadLongSymbolicRef(t *testing.T) {
	root := t.TempDir()
	dirs := Directories{Worktree: root, Common: root}
	for _, n := range []int{127, 128, 129, 256} {
		value := "ref: refs/" + strings.Repeat("x", n-len("ref: refs/"))
		if err := os.WriteFile(filepath.Join(root, "HEAD"), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		if refs, ok := dirs.ReadRefs(); !ok || refs["HEAD"] != value {
			t.Fatalf("lost %d-byte symbolic ref: %v", n, refs)
		}
	}
}

func BenchmarkReadRefs(b *testing.B) {
	root := b.TempDir()
	dirs := Directories{Worktree: root, Common: root}
	heads := filepath.Join(root, "refs", "heads")
	if err := os.MkdirAll(heads, 0755); err != nil {
		b.Fatal(err)
	}
	for i := range 200 {
		if err := os.WriteFile(filepath.Join(heads, strconv.Itoa(i)), []byte(strings.Repeat("a", 40)+"\n"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if refs, ok := dirs.ReadRefs(); !ok || len(refs) != 200 {
			b.Fatal("missing refs")
		}
	}
}

func TestFilteredPackedRefs(t *testing.T) {
	root := t.TempDir()
	dirs := Directories{Worktree: root, Common: root}
	first, last := strings.Repeat("a", 40), strings.Repeat("b", 64)
	data := "# pack-refs with: peeled\n" + first + " refs/heads/first\n" +
		strings.Repeat(first+" refs/heads-old/other\n^"+last+"\n", 500) +
		"bad refs/heads/invalid\n" + last + " refs/heads/last"
	if err := os.WriteFile(filepath.Join(root, "packed-refs"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	refs, ok := dirs.ReadRefs("refs/heads/")
	if !ok || len(refs) != 2 || refs["refs/heads/first"] != first || refs["refs/heads/last"] != last {
		t.Fatalf("filtered refs = %v, %v", refs, ok)
	}
	for ref, want := range map[Ref]string{"refs/heads/first": first, "refs/heads/last": last, "refs/heads/invalid": "", "refs/heads/las": ""} {
		if got, ok := dirs.ReadRef(ref); !ok || got != want {
			t.Errorf("%s = %q, %v, want %q", ref, got, ok, want)
		}
	}
}

func TestPackedRefReadFailureDiscardsPartialResults(t *testing.T) {
	root := t.TempDir()
	dirs := Directories{Worktree: root, Common: root}
	id := strings.Repeat("a", 40)
	data := id + " refs/heads/main\n" + strings.Repeat("x", 1<<16) + "\n" + id + " refs/heads/last\n"
	if err := os.WriteFile(filepath.Join(root, "packed-refs"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if refs, ok := dirs.ReadRefs("refs/heads/"); ok || refs != nil {
		t.Fatalf("partial snapshot = %v, %v", refs, ok)
	}
	if _, ok := dirs.ReadRef("refs/heads/last"); ok {
		t.Fatal("treated a failed scan as a missing ref")
	}
}

func BenchmarkPackedRefs(b *testing.B) {
	root := b.TempDir()
	dirs := Directories{Worktree: root, Common: root}
	id := strings.Repeat("a", 40)
	const queue = "refs/trib/queue/main"
	var packed strings.Builder
	packed.WriteString("# pack-refs with: peeled fully-peeled sorted \n")
	for i := range 10000 {
		packed.WriteString(id + " refs/tags/automated-release-build-v" + strconv.Itoa(10000+i) + "\n")
	}
	packed.WriteString(id + " " + queue + "\n")
	if err := os.WriteFile(filepath.Join(root, "packed-refs"), []byte(packed.String()), 0600); err != nil {
		b.Fatal(err)
	}
	b.Run("single", func(b *testing.B) {
		for b.Loop() {
			if got, ok := dirs.ReadRef(queue); !ok || got != id {
				b.Fatal(got, ok)
			}
		}
	})
	b.Run("namespace", func(b *testing.B) {
		want := id + " " + queue + "\n"
		for b.Loop() {
			if got, ok := dirs.ListRefs("refs/trib/queue/"); !ok || got != want {
				b.Fatal(got, ok)
			}
		}
	})
	b.Run("tags", func(b *testing.B) {
		for b.Loop() {
			if got, ok := dirs.ListRefs("refs/tags/"); !ok || strings.Count(got, "\n") != 10000 {
				b.Fatal("missing tags")
			}
		}
	})
	b.Run("all", func(b *testing.B) {
		for b.Loop() {
			if refs, ok := dirs.ReadRefs(); !ok || len(refs) != 10001 {
				b.Fatal(len(refs), ok)
			}
		}
	})
}
