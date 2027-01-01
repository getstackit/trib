package depot

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// A worker can have a new checkout but still have some of the required
// parts. Keep at most one snapshot's worth of compressed data per user,
// across all scopes. Eviction or concurrent writes only cost a download.
type partCache struct {
	dir, scope string
}

func newPartCache(grant string) *partCache {
	scope, _, _ := strings.Cut(grant, ".")
	dir, err := os.UserCacheDir()
	if err != nil || !validID(scope) {
		return nil
	}
	return &partCache{filepath.Join(dir, "trib", "depot-parts"), scope}
}

func (c *partCache) path(p snapshotPart) string {
	return filepath.Join(c.dir, c.scope+"-"+p.ID)
}

func (c *partCache) save(p snapshotPart, src *os.File) {
	if c == nil || os.MkdirAll(c.dir, 0700) != nil {
		return
	}
	// Recount and publish under a nonblocking lock across checkouts. A busy
	// disk cache is optional. Use the same eviction and atomic link as Depot.
	dir, err := os.Open(c.dir)
	if err != nil {
		return
	}
	defer dir.Close()
	if syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return
	}
	disk := service{dir: c.dir, limit: maxObject}
	if disk.recoverStorage() != nil {
		return
	}
	disk.put(c.path(p), io.NewSectionReader(src, 0, p.Bytes))
}

func verified(f *os.File, p snapshotPart) bool {
	h := sha256.New()
	n, err := io.Copy(h, io.NewSectionReader(f, 0, p.Bytes+1))
	return err == nil && n == p.Bytes && fmt.Sprintf("%x", h.Sum(nil)) == p.ID
}

func (s *snapshot) fetch(ctx context.Context, p snapshotPart, a *Activity) (*os.File, error) {
	if s.cache != nil {
		path := s.cache.path(p)
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			if f, err := os.Open(path); err == nil {
				if verified(f, p) {
					a.Reused += p.Bytes
					return f, nil
				}
				f.Close()
				os.Remove(path)
			}
		}
	}
	body, err := getNow(ctx, s.blobs, p.ID)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	f, err := os.CreateTemp("", "trib-download-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, io.LimitReader(body, p.Bytes+1))
	if err != nil || n != p.Bytes || !verified(f, p) {
		f.Close()
		return nil, errInvalid
	}
	a.Bytes += p.Bytes
	s.cache.save(p, f)
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
