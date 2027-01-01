// Package git runs Git subprocesses and captures their output.
package git

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/trace"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// Repository runs Git in Dir. Tests may intercept commands with Exec.
type Repository struct {
	Dir  string
	Exec func(*exec.Cmd) error
}

func (r Repository) TopLevel(ctx context.Context) (string, error) {
	return r.Run(ctx, "rev-parse", "--show-toplevel")
}

func (r Repository) CurrentBranch(ctx context.Context) (string, error) {
	// A plain local branch can be read directly. Git handles detached
	// HEAD, symbolic chains, other ref backends and subdirectories.
	if ctx.Err() == nil {
		if dir := r.plainGitDir(); dir != "" {
			dirs := Directories{Worktree: dir, Common: dir}
			if ref, id := dirs.ResolveRef("HEAD"); id != "" && strings.HasPrefix(ref.String(), "refs/heads/") {
				return strings.TrimPrefix(ref.String(), "refs/heads/"), nil
			}
		}
	}
	// --short can return heads/name when a tag also has this name.
	ref, err := r.Run(ctx, "symbolic-ref", "--quiet", "HEAD")
	return strings.TrimPrefix(ref, "refs/heads/"), err
}

func (r Repository) WriteTree(ctx context.Context) (string, error) {
	return r.Run(ctx, "write-tree")
}

// Remote bounds network operations even when the caller has no deadline.
func (r Repository) Remote(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	// Git localizes the reasons for a rejected push, even in porcelain mode.
	if len(args) > 0 && args[0] == "push" {
		return r.RunEnv(ctx, []string{"LC_ALL=C"}, "", args...)
	}
	return r.Run(ctx, args...)
}

func (r Repository) Run(ctx context.Context, args ...string) (string, error) {
	return r.Input(ctx, "", args...)
}

func (r Repository) Input(ctx context.Context, input string, args ...string) (string, error) {
	return r.RunEnv(ctx, nil, input, args...)
}

// RunEnv preserves stdout even when Git exits unsuccessfully.
func (r Repository) RunEnv(ctx context.Context, env []string, input string, args ...string) (string, error) {
	out, err := r.output(ctx, env, input, args...)
	return strings.TrimRight(out, "\n"), err
}

// Blob returns a file as it is, with the empty lines at its end.
func (r Repository) Blob(ctx context.Context, id string) (string, error) {
	return r.output(ctx, nil, "", "cat-file", "blob", id)
}

type gitLocation struct {
	path, executable string
}

var lastGit atomic.Pointer[gitLocation]

// Stick with the Git we found while PATH is unchanged and it is still
// executable. Leave searches that depend on the working directory to exec.
func gitCommand(ctx context.Context, args ...string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "git", args...)
	}
	path := os.Getenv("PATH")
	if last := lastGit.Load(); last != nil && path == last.path {
		if _, err := exec.LookPath(last.executable); err == nil {
			cmd := exec.CommandContext(ctx, last.executable, args...)
			cmd.Args[0] = "git"
			return cmd
		}
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	if cmd.Err == nil && filepath.IsAbs(cmd.Path) {
		for _, dir := range filepath.SplitList(path) {
			if !filepath.IsAbs(dir) {
				break
			}
			// Directories after the selected Git do not affect its lookup.
			if filepath.Join(dir, "git") == cmd.Path {
				lastGit.Store(&gitLocation{path, cmd.Path})
				break
			}
		}
	}
	return cmd
}

func (r Repository) output(ctx context.Context, env []string, input string, args ...string) (string, error) {
	var stdout bytes.Buffer
	err := r.runTo(ctx, env, input, &stdout, args...)
	return stdout.String(), err
}

func (r Repository) runTo(ctx context.Context, env []string, input string, stdout io.Writer, args ...string) error {
	cmd := gitCommand(ctx, args...)
	cmd.Dir = r.Dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdin = strings.NewReader(input)
	// Killed outright, git leaves its lock files behind, and nothing can change those refs again.
	cmd.Cancel = func() error {
		cmd.WaitDelay = time.Second // nobody wants the answer any more
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	// Git's helpers can outlive it and hold its output open. On a busy machine the last of what
	// git said can also take more than a second to get here.
	cmd.WaitDelay = 10 * time.Second
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = stdout, &stderr
	run := r.Exec
	if run == nil {
		run = (*exec.Cmd).Run
	}
	region := trace.StartRegion(ctx, "git "+args[0])
	err := run(cmd)
	region.End()
	if err != nil {
		err = fmt.Errorf("git %s: %w\n%s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return err
}

// TreeFiles reads optional files from one tree in one cat-file process.
// Missing paths and entries that aren't blobs are absent from the result.
func (r Repository) TreeFiles(ctx context.Context, tree string, paths []string) (map[string]string, error) {
	if !IsID(tree) {
		return nil, fmt.Errorf("invalid tree ID %q", tree)
	}
	var input strings.Builder
	for _, path := range paths {
		if strings.ContainsAny(path, "\n\x00") {
			return nil, fmt.Errorf("invalid batch path %q", path)
		}
		input.WriteString(tree + ":" + path + "\n")
	}
	out, err := r.output(ctx, nil, input.String(), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	files := make(map[string]string, len(paths))
	for _, path := range paths {
		header, rest, ok := strings.Cut(out, "\n")
		if !ok {
			return nil, fmt.Errorf("missing cat-file response for %q", path)
		}
		out = rest
		if header == tree+":"+path+" missing" {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || !IsID(fields[0]) {
			return nil, fmt.Errorf("unexpected cat-file header %q", header)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 || size >= len(out) || out[size] != '\n' {
			return nil, fmt.Errorf("invalid cat-file size for %q", path)
		}
		if fields[1] == "blob" {
			files[path] = out[:size]
		}
		out = out[size+1:]
	}
	if out != "" {
		return nil, fmt.Errorf("extra cat-file output")
	}
	return files, nil
}
