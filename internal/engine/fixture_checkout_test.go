package engine

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/format/index"
)

// Only the empty fixture template has this fixed layout and identity.
// Each test needs its own log path in trib.yaml, hence its own first commit.
func firstCheckout(ctx context.Context, r Repo, settings []byte) error {
	const name = "trib.yaml"
	if err := os.WriteFile(filepath.Join(r.Dir, name), settings, 0644); err != nil {
		return err
	}
	config, ok := r.shared("config")
	if !ok {
		return fmt.Errorf("cannot read fixture config")
	}
	newHash := sha1.New
	if usesSHA256.MatchString(config) {
		newHash = sha256.New
	}
	batch := objectBatch{repo: r, newHash: newHash, storage: &simReports{repo: r}}
	blob := batch.add(3, "blob", settings)
	tree := batch.add(2, "tree", append([]byte("100644 "+name+"\x00"), blob...))
	now := time.Now()
	who := fmt.Sprintf("t <t@example.com> %d %s", now.Unix(), now.Format("-0700"))
	commit := batch.add(1, "commit", fmt.Appendf(nil, "tree %x\nauthor %s\ncommitter %s\n\nfirst\n", tree, who, who))
	if err := batch.store(ctx); err != nil {
		return err
	}
	var data bytes.Buffer
	id, _ := plumbing.FromBytes(blob)
	entry := &index.Entry{Name: name, Hash: id, Mode: filemode.Regular, Size: uint32(len(settings))}
	if err := index.NewEncoder(&data, newHash()).Encode(&index.Index{Version: 2, Entries: []*index.Entry{entry}}); err != nil {
		return err
	}
	dir := filepath.Join(r.Dir, ".git")
	if err := os.WriteFile(filepath.Join(dir, "index"), data.Bytes(), 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "refs", "heads", "main"), fmt.Appendf(nil, "%x\n", commit), 0644)
}

func TestFirstCheckoutMatchesGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r := Repo{Dir: t.TempDir()}
		if _, err := r.run("init", "-q", "--initial-branch=main", "--template=", "--object-format="+format); err != nil {
			t.Fatal(err)
		}
		before := gitRuns(r.Dir)
		if err := firstCheckout(t.Context(), r, []byte("settings\n")); err != nil || gitRuns(r.Dir) != before {
			t.Fatal("initial checkout", err)
		}
		run := func(args ...string) string {
			t.Helper()
			out, err := r.run(args...)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		if run("status", "--porcelain") != "" || run("write-tree") != run("rev-parse", "HEAD^{tree}") {
			t.Fatal("index or checkout differs from HEAD")
		}
		head := run("rev-parse", "HEAD")
		when := run("show", "-s", "--format=%cI", head)
		want, err := r.commands().RunEnv(t.Context(), []string{"GIT_AUTHOR_DATE=" + when, "GIT_COMMITTER_DATE=" + when}, "first\n", "commit-tree", "HEAD^{tree}")
		if err != nil || head != want {
			t.Fatal("initial commit differs", head, want, err)
		}
		run("fsck", "--strict")
	}
}

func BenchmarkFirstCheckout(b *testing.B) {
	for _, method := range []string{"git", "native"} {
		b.Run(method, func(b *testing.B) {
			contents := []byte("checks: {}\n")
			for b.Loop() {
				b.StopTimer()
				r := Repo{Dir: b.TempDir()}
				if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				if method == "native" {
					if err := firstCheckout(b.Context(), r, contents); err != nil {
						b.Fatal(err)
					}
				} else {
					if err := os.WriteFile(filepath.Join(r.Dir, "trib.yaml"), contents, 0644); err != nil {
						b.Fatal(err)
					}
					if _, err := r.run("add", "trib.yaml"); err != nil {
						b.Fatal(err)
					}
					if _, err := r.run("commit", "-qm", "first"); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
