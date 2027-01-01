package depot

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

const maxExpanded = 512 << 20
const maxFiles = 50000

var errInvalid = errors.New("invalid depot output")

// Keep the key and checksum inside the format so even a misplaced archive
// is a miss. Reject links, devices and oversized trees.
func packTimed(f *os.File, out, key string, ms int64) error {
	h := sha256.New()
	io.WriteString(h, key)
	gz, _ := gzip.NewWriterLevel(io.MultiWriter(f, h), gzip.BestSpeed)
	gz.Comment = strconv.FormatInt(ms, 10)
	tw := tar.NewWriter(gz)
	remaining := int64(maxExpanded)
	count := 0
	err := filepath.WalkDir(out, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		count++
		if count > maxFiles || (!info.IsDir() && !info.Mode().IsRegular()) {
			return errInvalid
		}
		name, err := filepath.Rel(out, path)
		if err != nil {
			return err
		}
		head, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		head.Name = filepath.ToSlash(name)
		remaining -= head.Size
		if remaining < 0 {
			return errInvalid
		}
		if err := tw.WriteHeader(head); err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.CopyN(tw, src, head.Size)
		return err
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if _, err := f.Write(h.Sum(nil)); err != nil {
		return err
	}
	if info, err := f.Stat(); err != nil || info.Size() > maxObject {
		return errInvalid
	}
	return nil
}

func unpack(body io.Reader, out, key string, a *Activity) error {
	dir, err := os.MkdirTemp(filepath.Dir(out), ".restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	f, err := os.CreateTemp(dir, "archive-")
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(body, maxObject+1))
	if err != nil || n > maxObject || n <= sha256.Size {
		return errInvalid
	}
	size := n - sha256.Size
	h := sha256.New()
	io.WriteString(h, key)
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, size)); err != nil {
		return err
	}
	var sum [sha256.Size]byte
	if _, err := f.ReadAt(sum[:], size); err != nil || !bytes.Equal(sum[:], h.Sum(nil)) {
		return errInvalid
	}
	gz, err := gzip.NewReader(io.NewSectionReader(f, 0, size))
	if err != nil {
		return err
	}
	defer gz.Close()
	a.Build, _ = strconv.ParseInt(gz.Comment, 10, 64)
	a.Bytes = n
	tr := tar.NewReader(io.LimitReader(gz, maxExpanded+64<<20))
	target := filepath.Join(dir, "out")
	remaining := int64(maxExpanded)
	for count := 0; ; count++ {
		head, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil || count >= maxFiles || !fs.ValidPath(head.Name) {
			return errInvalid
		}
		path := filepath.Join(target, head.Name)
		switch head.Typeflag {
		case tar.TypeDir:
			if err := os.Mkdir(path, 0700); err != nil {
				return err
			}
		case tar.TypeReg:
			remaining -= head.Size
			if remaining < 0 {
				return errInvalid
			}
			dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600|os.FileMode(head.Mode)&0111)
			if err != nil {
				return err
			}
			_, err = io.CopyN(dst, tr, head.Size)
			if err = errors.Join(err, dst.Close()); err != nil {
				return err
			}
		default:
			return errInvalid
		}
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return errInvalid
	}
	return os.Rename(target, out)
}
