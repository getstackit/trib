package depot

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// A commit publishes a complete index last. It never references another
// commit's index. A missing part makes the whole snapshot a miss.
const (
	indexLimit = 8 << 20
	partTarget = 16 << 20
	partLimit  = 64
)

type snapshotIndex struct {
	Key   string
	Dirs  []string
	Parts []snapshotPart
}
type snapshotPart struct {
	ID    string
	Bytes int64
	Files []snapshotFile
}
type snapshotFile struct {
	Name string // empty entries are skipped bytes in an otherwise live part
	Size int64
	Exec fs.FileMode
}

type snapshot struct {
	blobs  Store
	cache  *partCache
	base   snapshotIndex
	hashes map[string][sha256.Size]byte
}

func (index snapshotIndex) valid(key string) bool {
	if index.Key != key || len(index.Parts) > partLimit || len(index.Dirs) == 0 || index.Dirs[0] != "." {
		return false
	}
	entries := len(index.Dirs)
	var raw, compressed int64
	for _, dir := range index.Dirs {
		if !safeName(dir) {
			return false
		}
	}
	for _, part := range index.Parts {
		if !validID(part.ID) || part.Bytes <= 0 || part.Bytes > maxObject-compressed || len(part.Files) == 0 {
			return false
		}
		compressed += part.Bytes
		entries += len(part.Files)
		for _, f := range part.Files {
			if f.Size < 0 || f.Size > maxExpanded-raw || f.Exec&^0111 != 0 || f.Name != "" && !safeName(f.Name) {
				return false
			}
			raw += f.Size
		}
	}
	return entries <= maxFiles
}

func safeName(name string) bool {
	return fs.ValidPath(name) && !strings.ContainsAny(name, "\\\x00") && filepath.IsLocal(name)
}

// Keep the index self-checking just like ordinary build archives.
func readIndex(r io.Reader, key string) (snapshotIndex, int64, error) {
	var index snapshotIndex
	data, err := io.ReadAll(io.LimitReader(r, indexLimit+1))
	n := len(data) - sha256.Size
	if err != nil || n <= 0 || len(data) > indexLimit {
		return index, 0, errInvalid
	}
	sum := sha256.Sum256(data[:n])
	if !bytes.Equal(sum[:], data[n:]) || json.Unmarshal(data[:n], &index) != nil || !index.valid(key) {
		return index, 0, errInvalid
	}
	return index, int64(len(data)), nil
}

func (s *snapshot) restore(ctx context.Context, body io.Reader, out, key string, a *Activity) error {
	// All groups together get the same network budget as a single archive.
	ctx, cancel := context.WithTimeout(ctx, transport.Timeout)
	defer cancel()
	index, n, err := readIndex(body, key)
	if err != nil {
		return err
	}
	a.Bytes = n
	dir, err := os.MkdirTemp(filepath.Dir(out), ".snapshot-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for _, name := range index.Dirs[1:] {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			return err
		}
	}
	hashes := make(map[string][sha256.Size]byte)
	for _, p := range index.Parts {
		if err := s.extract(ctx, p, dir, hashes, a); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return errInvalid
	}
	if err := os.Rename(dir, out); err != nil {
		return err
	}
	s.base, s.hashes = index, hashes
	return nil
}

func (s *snapshot) extract(ctx context.Context, p snapshotPart, dir string, hashes map[string][sha256.Size]byte, a *Activity) error {
	f, err := s.fetch(ctx, p, a)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	for _, entry := range p.Files {
		if entry.Name == "" {
			if _, err := io.CopyN(io.Discard, gz, entry.Size); err != nil {
				return err
			}
			continue
		}
		dst, err := os.OpenFile(filepath.Join(dir, entry.Name), os.O_WRONLY|os.O_EXCL|os.O_CREATE, 0600|entry.Exec)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.CopyN(io.MultiWriter(h, dst), gz, entry.Size)
		if err = errors.Join(err, dst.Close()); err != nil {
			return err
		}
		hashes[entry.Name] = [sha256.Size]byte(h.Sum(nil))
	}
	var extra [1]byte
	if n, err := gz.Read(extra[:]); n != 0 || !errors.Is(err, io.EOF) {
		return errInvalid
	}
	return nil
}

func (s *snapshot) scan(out, key string) (snapshotIndex, []snapshotFile, error) {
	index := snapshotIndex{Key: key}
	var files []snapshotFile
	var total int64
	err := filepath.WalkDir(out, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(out, path)
		if err != nil || !utf8.ValidString(name) || !safeName(name) || len(files)+len(index.Dirs) >= maxFiles {
			return errInvalid
		}
		if d.IsDir() {
			index.Dirs = append(index.Dirs, name)
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxExpanded-total {
			return errInvalid
		}
		total += info.Size()
		files = append(files, snapshotFile{Name: name, Size: info.Size(), Exec: info.Mode() & 0111})
		return nil
	})
	if err != nil || len(index.Dirs) == 0 {
		return index, nil, errInvalid
	}
	// Refresh periodically to bound historical bytes, file count and requests.
	if len(s.base.Parts) >= partLimit/2 {
		return index, files, nil
	}
	old := map[string]*snapshotFile{}
	var entries int
	for _, p := range s.base.Parts {
		entries += len(p.Files)
		for i := range p.Files {
			f := &p.Files[i]
			if f.Name != "" {
				old[f.Name] = f
			}
		}
	}
	if entries+len(index.Dirs)+len(files) > maxFiles {
		return index, files, nil
	}
	var changed []snapshotFile
	for _, f := range files {
		prev := old[f.Name]
		if prev != nil && *prev == f && matches(filepath.Join(out, f.Name), s.hashes[f.Name]) {
			delete(old, f.Name)
		} else {
			changed = append(changed, f)
		}
	}
	for _, f := range old {
		f.Name = ""
	}
	var retained int64
	for _, p := range s.base.Parts {
		live := false
		var dead int64
		for _, f := range p.Files {
			if f.Name != "" {
				live = true
			} else {
				dead += f.Size
			}
		}
		if live {
			retained += dead
			index.Parts = append(index.Parts, p)
		}
	}
	if retained > maxExpanded-total || retained > total/2 {
		index.Parts = nil
		return index, files, nil
	}
	return index, changed, nil
}

func matches(path string, want [sha256.Size]byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, io.LimitReader(f, maxExpanded+1))
	return err == nil && bytes.Equal(h.Sum(nil), want[:])
}

func (s *snapshot) publish(ctx context.Context, store Store, out, key string, a *Activity) error {
	ctx, cancel := context.WithTimeout(ctx, transport.Timeout)
	defer cancel()
	index, files, err := s.scan(out, key)
	if err != nil {
		return err
	}
	for len(files) > 0 {
		var size int64
		count := 0
		for count < len(files) && size < partTarget {
			size += files[count].Size
			count++
		}
		p, err := s.upload(ctx, out, files[:count])
		if err != nil {
			return err
		}
		a.Sent += p.Bytes
		index.Parts = append(index.Parts, p)
		files = files[count:]
	}
	if !index.valid(key) {
		return errInvalid
	}
	data, err := json.Marshal(index)
	if err != nil || len(data)+sha256.Size > indexLimit {
		return errInvalid
	}
	sum := sha256.Sum256(data)
	f, err := os.CreateTemp("", "trib-index-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(append(data, sum[:]...)); err != nil {
		return err
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := store.Put(ctx, key, f); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	a.Sent += int64(len(data) + sha256.Size)
	return nil
}

func (s *snapshot) upload(ctx context.Context, out string, files []snapshotFile) (snapshotPart, error) {
	p := snapshotPart{Files: files}
	f, err := os.CreateTemp("", "trib-part-")
	if err != nil {
		return p, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	gz, _ := gzip.NewWriterLevel(io.MultiWriter(f, h), gzip.BestSpeed)
	root, err := os.OpenRoot(out)
	if err != nil {
		return p, err
	}
	defer root.Close()
	for _, item := range files {
		src, err := root.Open(item.Name)
		if err != nil {
			return p, err
		}
		_, err = io.CopyN(gz, src, item.Size)
		src.Close()
		if err != nil {
			return p, err
		}
	}
	if err := gz.Close(); err != nil {
		return p, err
	}
	p.ID = fmt.Sprintf("%x", h.Sum(nil))
	p.Bytes, err = f.Seek(0, io.SeekCurrent)
	if err != nil || p.Bytes > maxObject {
		return p, errInvalid
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return p, err
	}
	if err := s.blobs.Put(ctx, p.ID, f); err != nil && !errors.Is(err, os.ErrExist) {
		return p, err
	}
	s.cache.save(p, f)
	return p, nil
}
