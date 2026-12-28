package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrackedStatusMatchesGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r := Repo{Dir: t.TempDir()}
		run := func(args ...string) string {
			t.Helper()
			out, err := r.run(args...)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		run("init", "-q", "--template=", "--object-format="+format)
		write := func(name, data string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(r.Dir, name), []byte(data), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir(filepath.Join(r.Dir, "dir"), 0755); err != nil {
			t.Fatal(err)
		}
		write("dir/file", "one")
		write("other", "two")
		run("add", "-A")
		run("commit", "-qm", "base")
		index := filepath.Join(r.Dir, ".git", "index")
		stamp := func(when time.Time) {
			t.Helper()
			if err := os.Chtimes(index, when, when); err != nil {
				t.Fatal(err)
			}
		}
		check := func(native bool) {
			t.Helper()
			before := gitRuns(r.Dir)
			got, err := r.trackedStatus()
			local := gitRuns(r.Dir) == before
			want := run("status", "--porcelain", "--untracked-files=no")
			if err != nil || got != want || native != local {
				t.Fatalf("%s: got %q native=%v want %q native=%v (%v)", format, got, local, want, native, err)
			}
		}
		write("untracked", "ignore")
		stamp(time.Now().Add(time.Second))
		check(true)
		stamp(time.Unix(123, 0))
		check(false)
		write("dir/file", "two")
		check(false)
		run("add", "dir/file")
		stamp(time.Now().Add(time.Second))
		check(false)
		run("restore", "--staged", "--worktree", "dir/file")
		run("rm", "-q", "other")
		check(false)
		run("reset", "-q", "--hard")
		if err := os.Chmod(filepath.Join(r.Dir, "other"), 0755); err != nil {
			t.Fatal(err)
		}
		check(false)
		if err := os.Remove(filepath.Join(r.Dir, "other")); err != nil {
			t.Fatal(err)
		}
		check(false)
	}
}

func BenchmarkTrackedStatus(b *testing.B) {
	r := Repo{Dir: b.TempDir()}
	if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
		b.Fatal(err)
	}
	if err := firstCheckout(b.Context(), r, []byte("settings\n")); err != nil {
		b.Fatal(err)
	}
	when := time.Now().Add(time.Second)
	if err := os.Chtimes(filepath.Join(r.Dir, ".git", "index"), when, when); err != nil {
		b.Fatal(err)
	}
	for _, method := range []string{"git", "index"} {
		b.Run(method, func(b *testing.B) {
			for b.Loop() {
				if method == "git" {
					if out, err := r.run("status", "--porcelain", "--untracked-files=no"); err != nil || out != "" {
						b.Fatal(out, err)
					}
				} else if !r.trackedClean() {
					b.Fatal("unexpected fallback")
				}
			}
		})
	}
}
