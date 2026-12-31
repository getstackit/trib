package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/getstackit/trib/internal/git"
)

// managedWatcher owns its refs, index and hooks. All linked worktrees use
// one lock, held until the watcher has stopped publishing reports.
func managedWatcher(ctx context.Context, dir string) (string, *os.File, error) {
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY"} {
		if os.Getenv(name) != "" {
			return "", nil, fmt.Errorf("unset %s before running a managed watcher", name)
		}
	}
	top, err := (git.Repository{Dir: dir}).TopLevel(ctx)
	if err != nil {
		return "", nil, err
	}
	repo := git.Repository{Dir: top}
	common, err := repo.Run(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", nil, err
	}
	url, err := repo.Run(ctx, "remote", "get-url", "origin")
	if err != nil || url == "" {
		return "", nil, errors.New("a managed watcher needs a remote named origin")
	}
	push, err := repo.Run(ctx, "remote", "get-url", "--push", "--all", "origin")
	if err != nil || push != url {
		return "", nil, errors.New("a managed watcher needs one origin address for both fetch and push")
	}
	if !filepath.IsAbs(url) && !strings.Contains(url, ":") {
		url = filepath.Join(top, url)
	}
	base := filepath.Join(common, "trib")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", nil, err
	}
	lock, err := os.OpenFile(filepath.Join(base, "watcher.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return "", nil, errors.New("a managed watcher is already running for this clone")
		}
		return "", nil, err
	}
	path := filepath.Join(base, "watcher")
	if err := prepareWatcher(ctx, path, url); err != nil {
		lock.Close()
		return "", nil, err
	}
	return path, lock, nil
}

func prepareWatcher(ctx context.Context, path, url string) error {
	if info, err := os.Lstat(path); err == nil {
		r := git.Repository{Dir: path}
		if root, err := r.TopLevel(ctx); !info.IsDir() || err != nil || root != path {
			return fmt.Errorf("expected a managed repository at %s", path)
		}
		for _, args := range [][]string{{"remote", "get-url", "origin"}, {"remote", "get-url", "--push", "--all", "origin"}} {
			if have, err := r.Run(ctx, args...); err != nil || have != url {
				return fmt.Errorf("origin differs from the managed watcher in %s, check the addresses before restarting it", path)
			}
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(path), "watcher-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	r := git.Repository{Dir: tmp}
	// The watcher's first fetch brings in everything it needs.
	if _, err := r.Run(ctx, "init", "-q", "--template="); err != nil {
		return err
	}
	if _, err := r.Run(ctx, "remote", "add", "--", "origin", url); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
