package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Whenever a job is stopped, others can still use the repository.
func TestAStoppedJobLeavesNoHalfCheckout(t *testing.T) {
	f := newFixture(t)
	job := Job{Check: "good", Command: "true", Commit: f.git("rev-parse", "HEAD")}
	l := newLocal(f.repo, 1)
	for after := range 20 {
		ctx, cancel := context.WithTimeout(t.Context(), time.Duration(after)*time.Millisecond)
		l.Run(ctx, job, io.Discard)
		cancel()
		left, err := os.ReadDir(filepath.Join(f.repo.Dir, ".git", "worktrees"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if len(left) > 0 {
			t.Fatalf("stopped after %d ms, it left %s", after, left[0].Name())
		}
	}
}

func TestCleanCheckoutMatchesGit(t *testing.T) {
	f := newFixture(t)
	f.write(".gitattributes", "*.txt text eol=crlf\n")
	f.write("file.txt", "one\ntwo\n")
	f.write("tool", "#!/bin/sh\n")
	f.git("update-index", "--chmod=+x", "tool")
	if err := os.Symlink("file.txt", filepath.Join(f.repo.Dir, "link")); err != nil {
		t.Fatal(err)
	}
	f.git("add", "link")
	f.git("commit", "-qm", "files")
	head := f.git("rev-parse", "HEAD")
	f.git("tag", "version")
	f.git("gc", "--quiet")
	f.write("file.txt", "staged\n")
	before := f.git("write-tree")
	trees := f.git("worktree", "list", "--porcelain")
	l := newLocal(f.repo, 2)
	for _, fallback := range []bool{false, true} {
		if fallback {
			f.git("config", "extensions.worktreeConfig", "true")
		}
		dir := filepath.Join(t.TempDir(), "check")
		remove, err := l.checkout(t.Context(), dir, head)
		if err != nil {
			t.Fatal(err)
		}
		r := Repo{Dir: dir}
		admin, err := r.run("rev-parse", "--git-dir")
		wantFast := !fallback && len(head) == 40
		if err != nil || strings.HasPrefix(filepath.Base(admin), "trib-check-") != wantFast {
			t.Errorf("fallback %v, git dir %q, error %v", fallback, admin, err)
		}
		if got := f.git("worktree", "list", "--porcelain"); !strings.Contains(got, "HEAD "+head+"\ndetached") {
			t.Errorf("missing detached check: %s", got)
		}
		for _, test := range []struct {
			args []string
			want string
		}{
			{[]string{"rev-parse", "version"}, head},
			{[]string{"write-tree"}, f.git("rev-parse", "HEAD^{tree}")},
			{[]string{"status", "--porcelain"}, ""},
		} {
			if got, err := r.run(test.args...); err != nil || got != test.want {
				t.Errorf("%v: %q, %v", test.args, got, err)
			}
		}
		if data, err := os.ReadFile(filepath.Join(dir, "link")); err != nil || string(data) != "one\r\ntwo\r\n" {
			t.Errorf("link contents %q: %v", data, err)
		}
		remove()
		if f.git("worktree", "list", "--porcelain") != trees || f.git("write-tree") != before {
			t.Fatal("check changed the source repository")
		}
	}
}

func TestFailedCheckoutRemovesRegistration(t *testing.T) {
	f := newFixture(t)
	f.write(".gitattributes", "trib.yaml filter=fail\n")
	f.git("commit", "-qm", "filter")
	f.git("config", "filter.fail.smudge", "false")
	f.git("config", "filter.fail.required", "true")
	head := f.git("rev-parse", "HEAD")
	before := f.git("worktree", "list", "--porcelain")
	l := newLocal(f.repo, 1)
	dir := filepath.Join(t.TempDir(), "check")
	if remove, err := l.checkout(t.Context(), dir, head); err == nil {
		remove()
		t.Fatal("ignored failing checkout filter")
	}
	if got := f.git("worktree", "list", "--porcelain"); got != before {
		t.Fatalf("remaining checkouts: %s", got)
	}
}

func TestConcurrentCleanCheckouts(t *testing.T) {
	f := newFixture(t)
	l := newLocal(f.repo, 4)
	head := f.git("rev-parse", "HEAD")
	before := f.git("worktree", "list", "--porcelain")
	var wg sync.WaitGroup
	for range 8 {
		dir := filepath.Join(t.TempDir(), "check")
		wg.Go(func() {
			remove, err := l.checkout(t.Context(), dir, head)
			if err != nil {
				t.Error(err)
				return
			}
			defer remove()
			if got, err := (Repo{Dir: dir}).run("rev-parse", "HEAD"); err != nil || got != head {
				t.Errorf("%q, %v", got, err)
			}
		})
	}
	wg.Wait()
	if got := f.git("worktree", "list", "--porcelain"); got != before {
		t.Fatalf("remaining checkouts: %s", got)
	}
}

func BenchmarkCleanCheckout(b *testing.B) {
	for _, files := range []int{1, 128} {
		r := Repo{Dir: b.TempDir()}
		if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
			b.Fatal(err)
		}
		for i := range files {
			if err := os.WriteFile(filepath.Join(r.Dir, fmt.Sprint(i)), []byte("contents\n"), 0644); err != nil {
				b.Fatal(err)
			}
		}
		if _, err := r.run("add", "."); err != nil {
			b.Fatal(err)
		}
		if _, err := r.run("commit", "-qm", "files"); err != nil {
			b.Fatal(err)
		}
		head, err := r.run("rev-parse", "HEAD")
		if err != nil {
			b.Fatal(err)
		}
		for _, name := range []string{"git", "hybrid", "fixture"} {
			b.Run(fmt.Sprintf("%d/%s", files, name), func(b *testing.B) {
				l := newLocal(r, 1)
				if name == "fixture" {
					l = fixtureLocal(r)
				}
				checkout := l.checkout
				if name == "git" {
					checkout = l.gitCheckout
				}
				dir := filepath.Join(b.TempDir(), "check")
				for b.Loop() {
					remove, err := checkout(b.Context(), dir, head)
					if err != nil {
						b.Fatal(err)
					}
					remove()
					if err := os.RemoveAll(dir); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
