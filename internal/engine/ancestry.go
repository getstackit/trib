package engine

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Parent links in an object describe the effective graph only in a
// complete repository with no grafts or replacement objects.
func (r Repo) plainHistory() bool {
	for _, name := range []string{"GIT_REPLACE_REF_BASE", "GIT_GRAFT_FILE", "GIT_SHALLOW_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES"} {
		if os.Getenv(name) != "" {
			return false
		}
	}
	dirs, ok := r.gitDirs()
	if !ok {
		return false
	}
	// These paths are usually absent. Check each time without allocating
	// FileInfo and PathError values or enumerating the repository's refs.
	for _, name := range []string{"shallow", "info/grafts", "refs/replace", "reftable"} {
		var info syscall.Stat_t
		err := syscall.Stat(filepath.Join(dirs.Common, name), &info)
		if errors.Is(err, syscall.ENOENT) {
			continue
		}
		if err != nil || name == "refs/replace" || name == "reftable" {
			return false
		}
		if data, ok := dirs.Shared(name); !ok || data != "" {
			return false
		}
	}
	return r.answers().noPackedReplacements(filepath.Join(dirs.Common, "packed-refs"))
}

// Git updates packed-refs by replacing the file. Remember only a
// successful check, keyed by the file we actually read, never its contents.
func (a *answers) noPackedReplacements(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return os.IsNotExist(err)
	}
	a.mu.Lock()
	last := a.plainPacked
	a.mu.Unlock()
	if last != nil && os.SameFile(last, info) && last.Size() == info.Size() && last.ModTime().Equal(info.ModTime()) {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return false
	}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if bytes.Contains(scanner.Bytes(), []byte(" refs/replace/")) {
			return false
		}
	}
	if scanner.Err() != nil {
		return false
	}
	a.mu.Lock()
	a.plainPacked = info
	a.mu.Unlock()
	return true
}

func commitLinks(data []byte) (string, []string, bool) {
	line, rest, _ := bytes.Cut(data, []byte("\n"))
	tree, ok := strings.CutPrefix(string(line), "tree ")
	if !ok || !isID(tree) {
		return "", nil, false
	}
	var parents []string
	for bytes.HasPrefix(rest, []byte("parent ")) {
		line, rest, _ = bytes.Cut(rest, []byte("\n"))
		id := string(line[len("parent "):])
		if len(id) != len(tree) || !isID(id) {
			return "", nil, false
		}
		parents = append(parents, id)
	}
	return tree, parents, bytes.HasPrefix(rest, []byte("author "))
}

func (r Repo) looseLinks(id string) (string, []string, bool) {
	if kind, data, ok := r.object(id); ok && kind == "commit" {
		return commitLinks(data)
	}
	return "", nil, false
}

// Check recent pushes without starting merge-base. A negative answer
// requires a complete walk and a valid commit on the other side. Stop
// early on a pack or a longer history and use Git's commit graph.
func (r Repo) nearAncestor(ref, want string) (on, known bool) {
	if !isID(want) {
		return false, false
	}
	if !isID(ref) {
		if !strings.HasPrefix(ref, "refs/") {
			return false, false
		}
		_, ref = r.resolve(ref)
	}
	if _, _, ok := r.looseLinks(want); !ok || !r.plainHistory() {
		return false, false
	}
	seen := map[string]bool{}
	queue := []string{ref}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if id == want {
			return true, true
		}
		if seen[id] {
			continue
		}
		if len(seen) >= 16 {
			return false, false
		}
		seen[id] = true
		_, parents, ok := r.looseLinks(id)
		if !ok {
			return false, false
		}
		queue = append(queue, parents...)
	}
	return false, true
}
