package depot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func restoreIndex(ctx context.Context, s *snapshot, manifest Store, out string, a *Activity) error {
	body, err := manifest.Get(ctx, "index")
	if err != nil {
		return err
	}
	defer body.Close()
	return s.restore(ctx, body, out, "index", a)
}

func TestSelectiveSnapshot(t *testing.T) {
	ctx := t.Context()
	store := directory(t.TempDir())
	a, b := directory(t.TempDir()), directory(t.TempDir())
	source := t.TempDir()
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(source, "keep", strings.Repeat("unchanged", 1024))
	write(source, "changed", "one")
	write(source, "deleted", "old")
	if err := os.Mkdir(filepath.Join(source, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	first := &snapshot{blobs: store}
	if err := first.publish(ctx, a, source, "index", &Activity{}); err != nil {
		t.Fatal(err)
	}
	second := &snapshot{blobs: store}
	next := filepath.Join(t.TempDir(), "checkout")
	if err := restoreIndex(ctx, second, a, next, &Activity{}); err != nil {
		t.Fatal(err)
	}
	write(next, "changed", "two")
	write(next, "added", "new")
	if err := os.Remove(filepath.Join(next, "deleted")); err != nil {
		t.Fatal(err)
	}
	if err := second.publish(ctx, b, next, "index", &Activity{}); err != nil {
		t.Fatal(err)
	}
	cache := &partCache{dir: t.TempDir(), scope: strings.Repeat("c", 64)}
	read := func() *snapshot {
		t.Helper()
		s := &snapshot{blobs: store, cache: cache}
		out := filepath.Join(t.TempDir(), "restored")
		activity := Activity{}
		if err := restoreIndex(ctx, s, b, out, &activity); err != nil {
			t.Fatal(err)
		}
		if len(s.base.Parts) != 2 || s.base.Parts[0].ID != second.base.Parts[0].ID {
			t.Fatal("reuploaded unchanged data")
		}
		for name, want := range map[string]string{"changed": "two", "added": "new", "keep": strings.Repeat("unchanged", 1024)} {
			f := filepath.Join(out, name)
			data, err := os.ReadFile(f)
			if err != nil || string(data) != want {
				t.Fatal(name, err)
			}
			if st, err := os.Stat(f); err != nil || st.Mode()&0100 == 0 {
				t.Fatal("lost executable bit")
			}
		}
		if _, err := os.Stat(filepath.Join(out, "deleted")); !os.IsNotExist(err) {
			t.Fatal("stale file")
		}
		if st, err := os.Stat(filepath.Join(out, "empty")); err != nil || !st.IsDir() {
			t.Fatal("lost empty directory")
		}
		return s
	}
	s := read()
	p, q := s.base.Parts[0], s.base.Parts[1]
	if err := os.Remove(cache.path(q)); err != nil {
		t.Fatal(err)
	}
	activity := Activity{}
	if err := restoreIndex(ctx, s, b, filepath.Join(t.TempDir(), "partial"), &activity); err != nil {
		t.Fatal(err)
	}
	if activity.Reused != p.Bytes || activity.Bytes <= q.Bytes {
		t.Fatal(activity)
	}
	// Damaged local data is refetched. A corrupt or missing remote group
	// cannot leave even the already verified files visible.
	if err := os.WriteFile(cache.path(q), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	read()
	s.cache = nil
	path := filepath.Join(string(store), q.ID)
	for _, damage := range []func() error{func() error { return os.WriteFile(path, []byte("bad"), 0600) }, func() error { return os.Remove(path) }} {
		if err := damage(); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "unpublished")
		if err := restoreIndex(ctx, s, b, out, &Activity{}); err == nil {
			t.Fatal("damaged snapshot restored")
		}
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			t.Fatal("partial snapshot visible")
		}
	}
	// Removing the delta cannot damage the earlier version.
	if err := restoreIndex(ctx, s, a, filepath.Join(t.TempDir(), "old"), &Activity{}); err != nil {
		t.Fatal(err)
	}
}

type refusePart struct{ Store }

func (refusePart) Put(context.Context, string, *os.File) error { return io.ErrUnexpectedEOF }

func TestSnapshotPublish(t *testing.T) {
	ctx := t.Context()
	store, index := directory(t.TempDir()), directory(t.TempDir())
	src := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(name, "result"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "worker one")
	s := snapshot{blobs: refusePart{store}}
	if err := s.publish(ctx, index, src, "index", &Activity{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err := index.Get(ctx, "index"); !os.IsNotExist(err) {
		t.Fatal("published failed upload")
	}
	other := t.TempDir()
	write(other, "worker two")
	var wg sync.WaitGroup
	for _, dir := range []string{src, other} {
		wg.Go(func() {
			s := snapshot{blobs: store}
			if err := s.publish(ctx, index, dir, "index", &Activity{}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	s.blobs = store
	target := filepath.Join(t.TempDir(), "winner")
	if err := restoreIndex(ctx, &s, index, target, &Activity{}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(target, "result")); err != nil || string(data) != "worker one" && string(data) != "worker two" {
		t.Fatal(data, err)
	}
}

func TestRejectSnapshot(t *testing.T) {
	for _, bad := range []snapshotFile{{Name: "../outside"}, {Name: "/root"}, {Name: "back\\slash"}, {Name: "file", Size: -1}, {Name: "file", Size: maxExpanded + 1}, {Name: "file", Exec: 0600}} {
		index := snapshotIndex{Key: "key", Dirs: []string{"."}, Parts: []snapshotPart{{ID: strings.Repeat("a", 64), Bytes: 1, Files: []snapshotFile{bad}}}}
		data, err := json.Marshal(index)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if _, _, err := readIndex(bytes.NewReader(append(data, sum[:]...)), "key"); err == nil {
			t.Fatal(bad)
		}
	}
	if _, _, err := readIndex(bytes.NewReader(make([]byte, 100)), "key"); err == nil {
		t.Fatal("ignored checksum")
	}
}
