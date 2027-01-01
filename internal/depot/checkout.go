package depot

import (
	"os"
	"path/filepath"
)

// Each kept checkout has an exclusive lock and its own fresh TMPDIR.
// Preserve absolute paths for compilers that include them in cache keys.
func packScratch() (string, error) {
	if tmp := os.Getenv("TMPDIR"); filepath.IsAbs(tmp) {
		dir := filepath.Join(tmp, "trib-pack")
		if os.Mkdir(dir, 0700) == nil {
			return dir, nil
		}
	}
	return os.MkdirTemp("", "trib-pack-")
}

// Keep one version per variable under the checkout's private Git directory.
// The checkout owner invalidates the whole directory when the check settings
// change or a clean run is requested. The cache key also covers tool versions.
type checkoutCache struct {
	slot, scratch, path, key string
	warm                     bool
}

func takeCache(dir, variable, path, key string) checkoutCache {
	if info, err := os.Lstat(".git"); err != nil || !info.IsDir() {
		return checkoutCache{}
	}
	slot := filepath.Join(".git", "trib-pack-"+variable)
	c := checkoutCache{slot: slot, scratch: dir, path: path, key: key}
	// Move the previous version into scratch before the command starts.
	// Cancellation, a failed command or a key change discards it with scratch.
	old := filepath.Join(dir, ".old-"+variable)
	if os.Rename(slot, old) != nil {
		return c
	}
	if info, err := os.Lstat(old); err != nil || !info.IsDir() {
		return c
	}
	source := filepath.Join(old, key)
	if info, err := os.Lstat(source); err == nil && info.IsDir() {
		c.warm = os.Rename(source, path) == nil
	}
	return c
}

func (c checkoutCache) keep() {
	if c.slot == "" {
		return
	}
	// The command controls the directory. Do not move a path through a
	// symlink out of scratch, or retain siblings of the declared subtree.
	root, err := os.OpenRoot(c.scratch)
	if err != nil {
		return
	}
	defer root.Close()
	rel, err := filepath.Rel(c.scratch, c.path)
	if err != nil {
		return
	}
	if info, err := root.Lstat(rel); err != nil || !info.IsDir() {
		return
	}
	saved := ".save-" + c.key
	if root.Mkdir(saved, 0700) != nil || root.Rename(rel, filepath.Join(saved, c.key)) != nil {
		return
	}
	if info, err := os.Lstat(".git"); err == nil && info.IsDir() {
		_ = os.Rename(filepath.Join(c.scratch, saved), c.slot)
	}
}
