package engine

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/format/index"

	"github.com/getstackit/trib/internal/git"
)

func (f *fixture) recordStaged(message string) {
	f.t.Helper()
	r := Repo{Dir: f.repo.Dir}
	if done, err := r.commitFixtureIndex(f.t.Context(), message); err != nil {
		f.t.Fatal(err)
	} else if !done {
		f.git("commit", "-q", "-m", message)
	}
}

// The shared test clones have one writer for the index, a fixed identity
// and no hooks. Keep complex indexes, empty commits and Git operations in
// progress on the real commit command. Git still checks the branch lease.
func (r Repo) commitFixtureIndex(ctx context.Context, message string) (bool, error) {
	if sessionFor(r) == nil || message == "" || strings.ContainsAny(message, "\r\n\x00") || strings.TrimSpace(message) != message ||
		os.Getenv("GIT_INDEX_FILE") != "" || os.Getenv("GIT_AUTHOR_DATE") != "" || os.Getenv("GIT_COMMITTER_DATE") != "" || !r.plainHistory() {
		return false, nil
	}
	dirs, ok := r.gitDirs()
	if !ok || dirs.Worktree != filepath.Join(r.Dir, ".git") {
		return false, nil
	}
	for _, name := range []string{"index.lock", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-apply", "rebase-merge", "sequencer"} {
		if _, err := os.Lstat(filepath.Join(dirs.Worktree, name)); !os.IsNotExist(err) {
			return false, nil
		}
	}
	ref, head := dirs.ResolveRef("HEAD")
	if !ref.IsBranch() || !isID(head) {
		return false, nil
	}
	old, _, ok := r.looseLinks(head)
	if !ok {
		return false, nil
	}
	batch, ok := checkoutBatch(r)
	if !ok {
		return false, nil
	}
	data, err := os.ReadFile(filepath.Join(dirs.Worktree, "index"))
	var idx index.Index
	if err != nil || index.NewDecoder(bytes.NewReader(data), batch.newHash()).Decode(&idx) != nil ||
		idx.Version != 2 || idx.ResolveUndo != nil {
		return false, nil
	}
	var buf bytes.Buffer
	last := ""
	for _, e := range idx.Entries {
		if e.Stage != 0 || e.SkipWorktree || e.IntentToAdd || e.Mode != filemode.Regular || strings.Contains(e.Name, "/") || e.Name <= last {
			return false, nil
		}
		last = e.Name
		buf.WriteString("100644 " + e.Name + "\x00")
		buf.Write(e.Hash.Bytes())
	}
	tree := batch.add(2, "tree", buf.Bytes())
	if hex.EncodeToString(tree) == old {
		return false, nil
	}
	now := time.Now()
	who := fmt.Sprintf("t <t@example.com> %d %s", now.Unix(), now.Format("-0700"))
	id := batch.add(1, "commit", fmt.Appendf(nil, "tree %x\nparent %s\nauthor %s\ncommitter %s\n\n%s\n", tree, head, who, who, message))
	if err := batch.store(ctx); err != nil {
		return false, err
	}
	tx := git.Transaction{{Ref: ref, Old: head, New: hex.EncodeToString(id)}}
	return true, r.updateRefs(tx.UpdateRefInput())
}

func TestFixtureIndexCommitMatchesGit(t *testing.T) {
	a, _ := twoMachines(t)
	base := a.git("rev-parse", "HEAD")
	for _, name := range []string{"one", "two"} {
		a.git("switch", "-qc", name, base)
		a.write(name, "hello\n")
		a.write("other", "world\n")
		tree := a.git("write-tree")
		if err := os.WriteFile(filepath.Join(a.repo.Dir, name), []byte("unstaged\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if done, err := a.repo.commitFixtureIndex(t.Context(), name); !done || err != nil {
			t.Fatal(done, err)
		}
		if a.git("rev-parse", "HEAD^") != base || a.git("rev-parse", "HEAD^{tree}") != tree ||
			a.git("show", "HEAD:"+name) != "hello" || a.git("log", "-1", "--format=%an <%ae> %s") != "t <t@example.com> "+name {
			t.Fatal("committed the wrong index, parent or identity")
		}
		if done, err := a.repo.commitFixtureIndex(t.Context(), "empty"); done || err != nil {
			t.Fatal("accepted empty commit", err)
		}
		a.git("restore", name)
	}
	if a.git("rev-parse", "main") != base {
		t.Fatal("moved main")
	}
	a.write("pending", "change")
	lock := filepath.Join(a.repo.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if done, err := a.repo.commitFixtureIndex(t.Context(), "locked"); done || err != nil {
		t.Fatal("ignored another index writer", err)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	a.write("nested/file", "data")
	if done, err := a.repo.commitFixtureIndex(t.Context(), "nested"); done || err != nil {
		t.Fatal("expected fallback", err)
	}
	a.git("fsck", "--strict")
}

func BenchmarkFixtureIndexCommit(b *testing.B) {
	for _, method := range []string{"git", "index"} {
		b.Run(method, func(b *testing.B) {
			r := Repo{Dir: b.TempDir()}
			if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
				b.Fatal(err)
			}
			if err := firstCheckout(b.Context(), r, []byte("settings\n")); err != nil {
				b.Fatal(err)
			}
			shareGit(b, r)
			for i := 0; b.Loop(); i++ {
				if err := os.WriteFile(filepath.Join(r.Dir, "file"), fmt.Appendf(nil, "%d", i), 0644); err != nil {
					b.Fatal(err)
				}
				if !stageFixture(r, "file") {
					b.Fatal("staging")
				}
				if method == "git" {
					if _, err := r.run("commit", "-q", "-m", "update"); err != nil {
						b.Fatal(err)
					}
				} else if done, err := r.commitFixtureIndex(b.Context(), "update"); !done || err != nil {
					b.Fatal(done, err)
				}
			}
		})
	}
}
