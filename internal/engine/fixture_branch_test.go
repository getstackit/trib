package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func (f *fixture) branchOff(branch, on string) {
	f.t.Helper()
	f.git("fetch", "-q", "origin")
	r := Repo{Dir: f.repo.Dir}
	if done, err := r.fixtureBranch(branch, on); err != nil {
		f.t.Fatal(err)
	} else if !done {
		f.git("switch", "-q", "-c", branch, on)
	}
}

// Older Git versions cannot change symbolic refs in a transaction.
// Probe with an aborted read against the empty template, never by
// retrying a potentially successful branch creation.
var canSwitchRef = sync.OnceValue(func() bool {
	r := Repo{Dir: filepath.Join(templates(), "work")}
	_, err := r.commands().Input(context.Background(), "start\noption no-deref\nsymref-verify HEAD refs/heads/main\nabort\n", "update-ref", "--stdin")
	return err == nil
})

func idleFixture(dir string) bool {
	for _, name := range []string{"index.lock", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-apply", "rebase-merge", "sequencer"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

// In these disposable clones a single writer creates a new branch and
// immediately commits on it. At the exact same commit there is no file
// or index change. Git creates the branch and retargets HEAD together.
// Keep actual checkouts, hooks and nonstandard names on git switch.
func (r Repo) fixtureBranch(branch, on string) (bool, error) {
	if !fixtureName.MatchString(branch) || !fixtureName.MatchString(on) || !canSwitchRef() {
		return false, nil
	}
	s := sessionFor(r)
	dirs, ok := r.gitDirs()
	if s == nil || !ok || dirs.Worktree != filepath.Join(r.Dir, ".git") || !idleFixture(dirs.Worktree) {
		return false, nil
	}
	refs, ok := r.refs()
	old, head := refs.Resolve("HEAD")
	start, id := refs.Resolve(on)
	target := "refs/heads/" + branch
	tracking := on == "origin/main" && start.String() == "refs/remotes/origin/main"
	if !ok || !strings.HasPrefix(old.String(), "refs/heads/") || !fixtureName.MatchString(old.String()) ||
		!isID(head) || id != head || refs[target] != "" ||
		!tracking && (start.String() != "refs/heads/"+on || refs["refs/remotes/"+on] != "") {
		return false, nil
	}
	// Match switch's default upstream for origin/main. Prepare the
	// config under lock before publishing any refs.
	config := filepath.Join(dirs.Common, "config")
	var pending string
	if tracking {
		lock, err := os.OpenFile(config+".lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return false, nil
		}
		pending = lock.Name()
		defer func() {
			if pending != "" {
				os.Remove(pending)
			}
		}()
		data, ok := dirs.Shared("config")
		if !ok || strings.Contains(data, "[branch \""+branch+"\"]") {
			lock.Close()
			return false, nil
		}
		_, err = fmt.Fprintf(lock, "%s[branch \"%s\"]\n\tremote = origin\n\tmerge = refs/heads/main\n", data, branch)
		if closeErr := lock.Close(); err != nil || closeErr != nil {
			return false, nil
		}
	}
	defer r.lockRefs()()
	input := fmt.Sprintf("create %s %s\noption no-deref\nsymref-update HEAD %s ref %s\n", target, head, target, old)
	if err := s.refs.update(nil, r.Dir, nil, input); err != nil {
		return false, err
	}
	if tracking {
		if err := os.Rename(pending, config); err != nil {
			return true, err
		}
		pending = ""
	}
	return true, nil
}

func TestFixtureBranchMatchesGit(t *testing.T) {
	if !canSwitchRef() {
		t.Skip("update-ref does not support symbolic refs")
	}
	a, b := twoMachines(t)
	for _, f := range []*fixture{a, b} {
		f.write("pending", "staged\n")
		if err := os.WriteFile(filepath.Join(f.repo.Dir, "pending"), []byte("unstaged\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]string{{"topic/one", "origin/main"}, {"next", "topic/one"}} {
		name, on := pair[0], pair[1]
		if done, err := a.repo.fixtureBranch(name, on); err != nil || !done {
			t.Fatal(done, err)
		}
		b.git("switch", "-q", "-c", name, on)
		for _, args := range [][]string{{"symbolic-ref", "HEAD"}, {"rev-parse", "HEAD"}, {"status", "--porcelain", "-b"}, {"ls-files", "--stage"}, {"for-each-ref", "--format=%(refname) %(upstream)", "refs/heads/" + name}} {
			want, err := b.repo.run(args...)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := a.repo.run(args...); err != nil || got != want {
				t.Fatalf("%v: got %q, want %q (%v)", args, got, want, err)
			}
		}
	}
	lock := filepath.Join(a.repo.Dir, ".git", "config.lock")
	if err := os.WriteFile(lock, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if done, err := a.repo.fixtureBranch("locked", "origin/main"); done || err != nil {
		t.Fatal("ignored a config writer", err)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	a.recordStaged("pending")
	if a.git("show", "next:pending") != "staged" || a.git("rev-parse", "topic/one") != a.git("rev-parse", "main") {
		t.Fatal("wrong branch or index")
	}
	for _, pair := range [][2]string{{"diff", "origin/main"}, {"main", "next"}, {"new", "missing"}} {
		if done, err := a.repo.fixtureBranch(pair[0], pair[1]); done || err != nil {
			t.Fatal("expected fallback", pair, done, err)
		}
	}
	a.git("fsck", "--strict")
}

// Include the first commit so the transaction writer's startup cost
// counts for both methods, even in a fresh clone.
func BenchmarkFixtureBranch(b *testing.B) {
	if !canSwitchRef() {
		b.Skip("no symbolic ref updates")
	}
	for _, method := range []string{"switch", "transaction"} {
		b.Run(method, func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				r := Repo{Dir: b.TempDir()}
				if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
					b.Fatal(err)
				}
				if err := firstCheckout(b.Context(), r, []byte("settings\n")); err != nil {
					b.Fatal(err)
				}
				if _, err := r.run("remote", "add", "origin", "."); err != nil {
					b.Fatal(err)
				}
				if _, err := r.run("update-ref", "refs/remotes/origin/main", "HEAD"); err != nil {
					b.Fatal(err)
				}
				shareGit(b, r)
				session := sessionFor(r)
				b.StartTimer()
				if method == "switch" {
					if _, err := r.run("switch", "-q", "-c", "topic", "origin/main"); err != nil {
						b.Fatal(err)
					}
				} else if done, err := r.fixtureBranch("topic", "origin/main"); !done || err != nil {
					b.Fatal(done, err)
				}
				if err := os.WriteFile(filepath.Join(r.Dir, "file"), nil, 0644); err != nil || !stageFixture(r, "file") {
					b.Fatal("stage", err)
				}
				if done, err := r.commitFixtureIndex(b.Context(), "add file"); !done || err != nil {
					b.Fatal(done, err)
				}
				session.refs.close()
			}
		})
	}
}
