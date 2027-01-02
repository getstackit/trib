package git

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// maxLoose is how many refs can have a file of their own. With more, reading them
// takes longer than asking git.
const maxLoose = 500

func (d Directories) fileRefs() bool {
	_, err := os.Lstat(filepath.Join(d.Common, "reftable"))
	return errors.Is(err, fs.ErrNotExist)
}

// Most loose refs fit in a small stack buffer. ReadAt leaves the offset at
// zero for longer symbolic targets and avoids a Stat to size every read.
func readLooseRef(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var buf [128]byte
	n, err := f.ReadAt(buf[:], 0)
	if errors.Is(err, io.EOF) {
		return strings.TrimSpace(string(buf[:n])), nil
	}
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(f)
	return strings.TrimSpace(string(data)), err
}

// ListRefs avoids opening loose refs outside the requested namespaces.
func (d Directories) ListRefs(under ...string) (string, bool) {
	refs, ok := d.ReadRefs(under...)
	if !ok {
		return "", false
	}
	return refs.List(under...), true
}

// ReadRefs reads HEAD and loose and packed refs. Supplying prefixes lets
// it skip unrelated refs. The snapshot can still include other refs.
// A false result means the caller must ask Git, including for reftable storage.
func (d Directories) ReadRefs(under ...string) (RefSnapshot, bool) {
	own, shared := d.Worktree, d.Common
	if !d.fileRefs() {
		return nil, false
	}
	loose := map[string]string{}
	read := func(path, name string) error {
		value, err := readLooseRef(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // it went away in the meantime
		}
		if IsID(value) || strings.HasPrefix(value, "ref: ") {
			loose[name] = value
		} else if err == nil {
			err = fs.ErrInvalid
		}
		return err
	}
	if (len(under) == 0 || overlaps([]byte("HEAD"), under)) && read(filepath.Join(own, "HEAD"), "HEAD") != nil {
		return nil, false
	}
	// WalkDir returns this clean root and paths under it. Keep the refs/
	// suffix without cleaning both paths again for every entry.
	root := filepath.Join(shared, "refs")
	start := len(root) - len("refs")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || strings.HasSuffix(path, ".lock") {
			return err
		}
		if d.IsDir() && len(under) == 0 {
			return nil
		}
		name := filepath.ToSlash(path[start:])
		if len(under) > 0 && !overlaps([]byte(name), under) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if len(loose) > maxLoose {
			return fs.ErrInvalid
		}
		return read(path, name)
	})
	if err != nil {
		return nil, false
	}
	// A symbolic ref may point outside the directories we visited.
	if len(under) > 0 {
		for _, value := range loose {
			if target, symbolic := strings.CutPrefix(value, "ref: "); symbolic && !overlaps([]byte(target), under) {
				return d.ReadRefs()
			}
		}
	}
	// This comes last, because git writes it before it removes the files of refs that are
	// in it from then on. A file wins if there is one.
	return d.withPacked(loose, under)
}

func (d Directories) withPacked(refs RefSnapshot, under []string) (RefSnapshot, bool) {
	add := func(line string) {
		id, name, ok := strings.Cut(line, " ")
		if !ok || !IsID(id) {
			return
		}
		if _, exists := refs[name]; !exists {
			refs[name] = id
		}
	}
	if len(under) > 0 {
		ok := d.scanPacked(func(line []byte) bool {
			_, name, ok := bytes.Cut(line, []byte(" "))
			if ok && overlaps(name, under) {
				add(string(line))
			}
			return true
		})
		if !ok {
			return nil, false
		}
		return refs, true
	}
	// A full snapshot can share one string across all packed names and IDs.
	packed, ok := d.Shared("packed-refs")
	if !ok {
		return nil, false
	}
	// Count ref names so peeled tag lines don't inflate the estimate.
	if n := strings.Count(packed, " refs/"); n > len(refs) {
		all := make(RefSnapshot, len(refs)+n)
		maps.Copy(all, refs)
		refs = all
	}
	for line := range strings.Lines(packed) {
		add(strings.TrimSuffix(line, "\n"))
	}
	return refs, true
}

// A directory can contain a requested prefix or lie below it.
func overlaps(name []byte, under []string) bool {
	for _, prefix := range under {
		p := []byte(strings.TrimSuffix(prefix, "/"))
		if refUnder(name, p) || refUnder(p, name) {
			return true
		}
	}
	return false
}

func refUnder(name, prefix []byte) bool {
	rest, ok := bytes.CutPrefix(name, prefix)
	return ok && (len(rest) == 0 || rest[0] == '/')
}

// ReadRef looks up one fully qualified ref. A loose ref wins over a packed
// one. Symbolic refs require the full snapshot or Git itself.
func (d Directories) ReadRef(ref Ref) (string, bool) {
	name := ref.String()
	if !strings.HasPrefix(name, "refs/") || !fs.ValidPath(name) || strings.Contains(name, "\\") {
		return "", false
	}
	if !d.fileRefs() {
		return "", false
	}
	id, err := readLooseRef(filepath.Join(d.Common, name))
	if err == nil {
		return id, IsID(id)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	ok := d.scanPacked(func(line []byte) bool {
		value, candidate, ok := bytes.Cut(line, []byte(" "))
		if ok && string(candidate) == name && IsID(string(value)) {
			id = string(value)
			return false
		}
		return true
	})
	return id, ok
}

// For filtered reads, copy only matching names and IDs out of the scan buffer.
// Returning false from visit stops the search at the first match.
func (d Directories) scanPacked(visit func(line []byte) bool) bool {
	f, err := os.Open(filepath.Join(d.Common, "packed-refs"))
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	defer f.Close()
	reader := bufio.NewReaderSize(f, 16*1024)
	for {
		line, err := reader.ReadSlice('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			// This includes a line too long for the buffer. Ask Git instead.
			return false
		}
		if !visit(bytes.TrimSuffix(line, []byte("\n"))) || err != nil {
			return true
		}
	}
}

// ResolveRef handles an exact ref or the worktree's HEAD. Leave shorthand,
// symbolic chains and ambiguous missing names to the snapshot resolver.
func (d Directories) ResolveRef(name string) (Ref, string) {
	if name == "HEAD" {
		value, err := readLooseRef(filepath.Join(d.Worktree, "HEAD"))
		if err != nil {
			return "", ""
		}
		if IsID(value) && d.fileRefs() {
			return "HEAD", value
		}
		target, ok := strings.CutPrefix(value, "ref: ")
		if !ok {
			return "", ""
		}
		name = target
	}
	if id, ok := d.ReadRef(Ref(name)); ok && id != "" {
		return Ref(name), id
	}
	return "", ""
}
