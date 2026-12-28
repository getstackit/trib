package engine

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/format/index"
	"golang.org/x/sys/unix"
)

// Land only needs to know whether to warn about tracked changes.
// Never cache this answer. Let Git resolve any uncertain or dirty path.
func (r Repo) trackedStatus() (string, error) {
	if r.trackedClean() {
		return "", nil
	}
	return r.git("status", "--porcelain", "--untracked-files=no")
}

func (r Repo) trackedClean() bool {
	if os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_COMMON_DIR") != "" || os.Getenv("GIT_CONFIG_PARAMETERS") != "" || os.Getenv("GIT_CONFIG_COUNT") != "" ||
		os.Getenv("GIT_INDEX_FILE") != "" || os.Getenv("GIT_WORK_TREE") != "" || !filepath.IsAbs(r.Dir) {
		return false
	}
	dirs, ok := r.gitDirs()
	if !ok || dirs.Worktree != filepath.Join(r.Dir, ".git") {
		return false
	}
	path := filepath.Join(dirs.Worktree, "index")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<10 || !r.plainHistory() {
		return false
	}
	config, ok := dirs.Shared("config")
	if !ok || strings.Contains(strings.ToLower(config), "worktree") || strings.Contains(strings.ToLower(config), "include") {
		return false
	}
	_, head := dirs.ResolveRef("HEAD")
	if !isID(head) {
		return false
	}
	tree, _, ok := r.looseLinks(head)
	if !ok {
		return false
	}
	data, err := os.ReadFile(path)
	var idx index.Index
	hash := sha1.New
	if len(head) == 64 {
		hash = sha256.New
	}
	if err != nil || len(data) < 12 || binary.BigEndian.Uint32(data[4:]) != 2 || binary.BigEndian.Uint32(data[8:]) > 128 ||
		index.NewDecoder(bytes.NewReader(data), hash()).Decode(&idx) != nil {
		return false
	}

	// Git's tree traversal and the index both order files by full path.
	// Check directories too, before following any path below them.
	i := 0
	clean := r.walkSmallTree(tree, func(mode, name string, id []byte) bool {
		var st unix.Stat_t
		if !filepath.IsLocal(name) || unix.Lstat(filepath.Join(r.Dir, name), &st) != nil {
			return false
		}
		if mode == "40000" {
			return st.Mode&unix.S_IFMT == unix.S_IFDIR
		}
		if i >= len(idx.Entries) || st.Mode&unix.S_IFMT != unix.S_IFREG {
			return false
		}
		e := idx.Entries[i]
		i++
		if e.Name != name || e.Stage != 0 || e.IntentToAdd || e.SkipWorktree || !bytes.Equal(e.Hash.Bytes(), id) {
			return false
		}
		if mode == "100644" && e.Mode == filemode.Regular && st.Mode&0100 == 0 ||
			mode == "100755" && e.Mode == filemode.Executable && st.Mode&0100 != 0 {
			// A file as new as the index may have been rewritten within
			// the same clock tick. Git checks its contents in that case.
			return e.ModifiedAt.Before(info.ModTime()) &&
				e.ModifiedAt.Equal(time.Unix(st.Mtim.Unix())) && e.CreatedAt.Equal(time.Unix(st.Ctim.Unix())) &&
				int64(e.Size) == st.Size && e.Dev == uint32(st.Dev) && e.Inode == uint32(st.Ino) && e.UID == st.Uid && e.GID == st.Gid
		}
		return false
	})
	if !clean || i != len(idx.Entries) {
		return false
	}
	now, err := os.Lstat(path)
	_, current := dirs.ResolveRef("HEAD")
	return err == nil && os.SameFile(info, now) && info.ModTime().Equal(now.ModTime()) && current == head
}
