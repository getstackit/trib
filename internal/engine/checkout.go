package engine

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// checkout owns the registration, while runClean owns the temporary files.
// Only use the files layout for ordinary detached checkouts. Let Git handle
// names that need resolution, worktree config, sparse checkouts and other
// repository formats, and set permissions for checks run as another user.
func (l *Local) checkout(ctx context.Context, dir, commit string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if l.as != nil || !isID(commit) || !filepath.IsAbs(dir) || os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_COMMON_DIR") != "" {
		return l.gitCheckout(ctx, dir, commit)
	}
	dirs, ok := l.repo.gitDirs()
	if !ok || !ordinaryWorktrees(dirs.Common, dir) {
		return l.gitCheckout(ctx, dir, commit)
	}
	// A tag ID needs peeling. Don't publish a missing or invalid HEAD.
	id, err := l.repo.commit(commit)
	if err != nil || !isID(id) {
		return l.gitCheckout(ctx, dir, commit)
	}
	admin, remove, err := l.register(dirs.Common, dir, id)
	if err != nil {
		return nil, err
	}
	if l.populate != nil {
		if done, err := l.populate(dir, admin, id); err != nil {
			remove()
			return nil, err
		} else if done {
			return remove, nil
		}
	}
	// The index and worktree are private. Git can populate both without
	// holding up other jobs, and cancellation can't leave a partial HEAD.
	var msg bytes.Buffer
	cmd := l.command(ctx, dir, &msg, "git", "--git-dir="+admin, "--work-tree="+dir, "-c", "core.hooksPath=/dev/null",
		"reset", "--quiet", "--hard", "--no-recurse-submodules", id, "--")
	if _, _, err := finish(ctx, cmd); err != nil {
		remove()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("checking out %s: %w\n%s", short(commit), err, msg.Bytes())
	}
	return remove, nil
}

func ordinaryWorktrees(common, dir string) bool {
	if !filepath.IsAbs(common) || strings.ContainsAny(common+dir, "\r\n") {
		return false
	}
	for _, name := range []string{"config.worktree", "reftable", "info/sparse-checkout"} {
		if _, err := os.Lstat(filepath.Join(common, name)); !os.IsNotExist(err) {
			return false
		}
	}
	if fi, err := os.Lstat(filepath.Join(common, "worktrees")); !os.IsNotExist(err) && (err != nil || !fi.IsDir()) {
		return false
	}
	data, err := os.ReadFile(filepath.Join(common, "config"))
	if err != nil {
		return false
	}
	config := strings.ToLower(string(data))
	for _, option := range []string{"extensions", "include", "sparsecheckout", "sharedrepository", "worktree"} {
		if strings.Contains(config, option) {
			return false
		}
	}
	return true
}

// register publishes a complete detached HEAD in one rename. The commit stays visible
// to Git during the check, including to pruning and concurrent fetches.
// Git itself builds the index and files, with its normal checkout filters.
func (l *Local) register(common, dir, commit string) (string, func(), error) {
	if err := os.Mkdir(dir, 0755); err != nil {
		return "", nil, err
	}
	staging, err := os.MkdirTemp(common, "trib-check-")
	if err != nil {
		return "", nil, err
	}
	published := false
	defer func() {
		if !published {
			os.RemoveAll(staging)
		}
	}()
	trees := filepath.Join(common, "worktrees")
	admin := filepath.Join(trees, filepath.Base(staging))
	link := filepath.Join(dir, ".git")
	if err := os.Mkdir(filepath.Join(staging, "refs"), 0755); err != nil {
		return "", nil, err
	}
	for path, value := range map[string]string{
		filepath.Join(staging, "commondir"): "../..",
		filepath.Join(staging, "gitdir"):    link,
		filepath.Join(staging, "HEAD"):      commit,
		link:                                "gitdir: " + admin,
	} {
		if err := os.WriteFile(path, []byte(value+"\n"), 0644); err != nil {
			return "", nil, err
		}
	}
	original, err := os.Stat(staging)
	if err != nil {
		return "", nil, err
	}
	l.trees.Lock()
	err = os.MkdirAll(trees, 0755)
	if err == nil {
		err = os.Rename(staging, admin)
	}
	l.trees.Unlock()
	if err != nil {
		return "", nil, err
	}
	published = true
	remove := func() {
		// Never follow the checkout's .git file after running the job.
		l.trees.Lock()
		current, err := os.Lstat(admin)
		if err != nil || !os.SameFile(original, current) {
			l.trees.Unlock()
			return
		}
		back, err := os.ReadFile(filepath.Join(admin, "gitdir"))
		moved := err == nil && string(back) == link+"\n" && os.Rename(admin, staging) == nil
		l.trees.Unlock()
		if moved {
			os.RemoveAll(staging)
		}
	}
	return admin, remove, nil
}

func (l *Local) gitCheckout(ctx context.Context, dir, commit string) (func(), error) {
	// The repository's own hooks are for people's checkouts, not this one. If git is killed here,
	// it leaves half a checkout behind, and then nobody can fetch from the repository any more.
	add := exec.CommandContext(context.WithoutCancel(ctx), "git", "-c", "core.hooksPath=/dev/null",
		"worktree", "add", "--quiet", "--detach", dir, commit)
	add.Dir, add.Env = l.repo.Dir, cleanEnv()
	l.trees.Lock()
	if err := ctx.Err(); err != nil {
		l.trees.Unlock()
		return nil, err
	}
	msg, err := add.CombinedOutput()
	l.trees.Unlock()
	if err != nil {
		return nil, fmt.Errorf("checking out %s: %w\n%s", short(commit), err, msg)
	}
	return func() {
		l.trees.Lock()
		defer l.trees.Unlock()
		l.repo.git("worktree", "remove", "--force", dir)
	}, nil
}
