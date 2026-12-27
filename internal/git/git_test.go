package git

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRepositoryFromSubdirectory(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	r := Repository{Dir: root}
	if _, err := r.Run(ctx, "init", "-q", "-b", "topic/sub"); err != nil {
		t.Fatal(err)
	}
	r.Dir = filepath.Join(root, "sub")
	if err := os.Mkdir(r.Dir, 0755); err != nil {
		t.Fatal(err)
	}
	top, err := r.TopLevel(ctx)
	want, _ := filepath.EvalSymlinks(root)
	if err != nil || top != want {
		t.Fatalf("top = %q, %v, want %q", top, err, want)
	}
	if got, err := r.CurrentBranch(ctx); err != nil || got != "topic/sub" {
		t.Fatalf("branch = %q, %v", got, err)
	}
	if _, err := r.WriteTree(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCommandOutputOnFailure(t *testing.T) {
	failure := errors.New("failed")
	r := Repository{Dir: t.TempDir(), Exec: func(cmd *exec.Cmd) error {
		if _, err := io.Copy(cmd.Stdout, cmd.Stdin); err != nil {
			t.Fatal(err)
		}
		return failure
	}}
	got, err := r.Input(t.Context(), "conflict\x00path\n", "merge-tree")
	if !errors.Is(err, failure) || got != "conflict\x00path" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRemoteRefs(t *testing.T) {
	r := Repository{Dir: t.TempDir()}
	ctx := t.Context()
	if found, err := r.RemoteRefs(ctx, "missing"); len(found) != 0 || err != nil {
		t.Fatalf("empty: %v %v", found, err)
	}
	if _, err := r.Run(ctx, "init", "-q", "-b", "topic/sub"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", "one", "--allow-empty"); err != nil {
		t.Fatal(err)
	}
	tip, err := r.Run(ctx, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	marker := Ref("refs/trib/requests/main/topic/sub")
	want := map[Ref]CommitID{Branch("topic/sub"): CommitID(tip), marker: CommitID(tip)}
	check := func(expected bool) {
		t.Helper()
		got, err := r.RemoteRefs(ctx, ".", Branch("topic/sub"), marker)
		if err != nil || maps.Equal(got, want) != expected {
			t.Fatalf("found=%v, err=%v, expected=%v, refs=%v", got, err, expected, want)
		}
	}
	check(false)
	if _, err := r.Run(ctx, "update-ref", marker.String(), tip); err != nil {
		t.Fatal(err)
	}
	check(true)
	want[marker] = "different"
	check(false)
	if _, err := r.RemoteRefs(ctx, "./missing", marker); err == nil {
		t.Fatal("missing remote treated as a changed tip")
	}
}

func TestTreeFilesPackedAndMissing(t *testing.T) {
	ctx := t.Context()
	r := Repository{Dir: t.TempDir()}
	run := func(args ...string) string {
		t.Helper()
		out, err := r.Run(ctx, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	run("init", "-qb", "main")
	if err := os.Mkdir(filepath.Join(r.Dir, "nested"), 0755); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"empty": "", "nested/a b": "a\x00b\n\n", "last": "end\n"}
	for path, data := range want {
		if err := os.WriteFile(filepath.Join(r.Dir, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run("add", ".")
	run("-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgSign=false", "commit", "-qm", "files")
	tree := run("rev-parse", "HEAD^{tree}")
	run("repack", "-adq")
	runs := 0
	r.Exec = func(cmd *exec.Cmd) error {
		runs++
		return cmd.Run()
	}
	got, err := r.TreeFiles(ctx, tree, []string{"empty", "missing", "nested", "nested/a b", "last"})
	if err != nil || !maps.Equal(got, want) || runs != 1 {
		t.Fatalf("files = %q, err = %v, Git calls = %d", got, err, runs)
	}
}

// Something can hold on to git's output for a moment after git is done. The answer is good.
func TestLateOutputCounts(t *testing.T) {
	t.Parallel()
	r := Repository{Dir: t.TempDir(), Exec: func(cmd *exec.Cmd) error {
		sh, err := exec.LookPath("sh")
		if err != nil {
			return err
		}
		cmd.Path, cmd.Args = sh, []string{"sh", "-c", "(sleep 1.5; echo late) & echo said"}
		return cmd.Run()
	}}
	if out, err := r.Run(t.Context(), "log"); err != nil || out != "said\nlate" {
		t.Errorf("got %q, %v", out, err)
	}
}

// A fetch that is stopped while it holds the locks on refs has to give them back, or no
// later fetch can change those refs.
func TestAStoppedFetchLeavesNoLocks(t *testing.T) {
	ctx := t.Context()
	remote, local := Repository{Dir: t.TempDir()}, Repository{Dir: t.TempDir()}
	run := func(r Repository, args ...string) {
		t.Helper()
		if _, err := r.Run(ctx, args...); err != nil {
			t.Fatal(err)
		}
	}
	run(remote, "init", "-q", "-b", "main")
	run(remote, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgSign=false", "commit", "-q", "--allow-empty", "-m", "one")
	run(local, "init", "-q", "-b", "main")
	// Git runs this hook while it holds the locks.
	hook := filepath.Join(local.Dir, ".git", "hooks", "reference-transaction")
	if err := os.MkdirAll(filepath.Dir(hook), 0755); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(t.TempDir(), "locked")
	script := "#!/bin/sh\ntest \"$1\" = prepared || exit 0\ntouch '" + locked + "'\nexec sleep 5\n"
	if err := os.WriteFile(hook, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	fetch := []string{"fetch", "-q", remote.Dir, "+refs/heads/main:refs/copy/main"}
	stopped, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() {
		_, err := local.Run(stopped, fetch...)
		done <- err
	}()
	lock := filepath.Join(local.Dir, ".git", "refs", "copy", "main.lock")
	for {
		if _, err := os.Stat(locked); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("the fetch ended before it was stopped: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if _, err := os.Stat(lock); err != nil {
		t.Fatalf("the fetch holds no lock: %v", err)
	}
	stop()
	if err := <-done; err == nil {
		t.Fatal("the fetch wasn't stopped")
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	run(local, fetch...)
}

func TestCurrentBranchFollowsHEAD(t *testing.T) {
	ctx := t.Context()
	r := Repository{Dir: t.TempDir()}
	run := func(args ...string) {
		t.Helper()
		if _, err := r.Run(ctx, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "topic")
	run("-c", "user.name=t", "-c", "user.email=t@example.org", "commit", "-qm", "first", "--allow-empty")
	run("tag", "topic")
	run("pack-refs", "--all")
	calls := 0
	r.Exec = func(cmd *exec.Cmd) error { calls++; return cmd.Run() }
	if got, err := r.CurrentBranch(ctx); got != "topic" || err != nil || calls != 0 {
		t.Fatal(got, err, calls)
	}
	run("switch", "--detach", "-q")
	if _, err := r.CurrentBranch(ctx); err == nil {
		t.Fatal("found a branch on detached HEAD")
	}
}

func TestGitCommandTracksPath(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{first, second} {
		if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	var path string
	repo := Repository{Exec: func(cmd *exec.Cmd) error {
		path = cmd.Path
		if cmd.Args[0] != "git" {
			t.Fatal(cmd.Args)
		}
		return cmd.Err
	}}
	check := func(dir string) {
		t.Helper()
		if _, err := repo.Run(t.Context(), "version"); err != nil || path != filepath.Join(dir, "git") {
			t.Fatalf("got %q, %v, want git in %q", path, err, dir)
		}
	}
	t.Setenv("PATH", first)
	check(first)
	check(first)
	t.Setenv("PATH", second+string(os.PathListSeparator)+first)
	check(second)
	if err := os.Remove(filepath.Join(second, "git")); err != nil {
		t.Fatal(err)
	}
	check(first)
	t.Setenv("PATH", second)
	if _, err := repo.Run(t.Context(), "version"); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("missing git: %v", err)
	}
}

func TestGitLookupWithRelativePath(t *testing.T) {
	where, fallback := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(fallback, "git"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "."+string(os.PathListSeparator)+fallback)
	for _, dir := range []string{where, fallback} {
		t.Chdir(dir)
		want, err := exec.LookPath("git")
		cmd := gitCommand(t.Context(), "version")
		if cmd.Path != want || (cmd.Err == nil) != (err == nil) || errors.Is(cmd.Err, exec.ErrDot) != errors.Is(err, exec.ErrDot) {
			t.Fatalf("got %q, %v, want %q, %v", cmd.Path, cmd.Err, want, err)
		}
	}
}

func BenchmarkGitCommand(b *testing.B) {
	// Exercise the setup cost before a fixture intercepts a Git command.
	git, err := exec.LookPath("git")
	if err != nil {
		b.Fatal(err)
	}
	b.Setenv("PATH", strings.Repeat(b.TempDir()+string(os.PathListSeparator), 16)+filepath.Dir(git)+string(os.PathListSeparator)+".")
	repo := Repository{Exec: func(cmd *exec.Cmd) error { return cmd.Err }}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := repo.Run(b.Context(), "version"); err != nil {
			b.Fatal(err)
		}
	}
}
