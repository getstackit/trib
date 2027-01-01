package depot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/adapterexec"
)

// Runner is a private invocation of the worker binary as the check user.
// No worktree files or tool output are ever read by the privileged worker.
const Runner = "depot-run-check"

const PackToken = "TRIB_DEPOT_PACK_TOKEN"
const PreviousToken = "TRIB_DEPOT_PREVIOUS_TOKEN"

type stores struct {
	exact, current, previous Store
}

func Programs(names []string) []string {
	if len(names) == 0 {
		names = []string{"go", "node"}
	}
	var programs []string
	for _, name := range names {
		if name == "" || strings.ContainsAny(name, "/\\") {
			continue
		}
		if path, err := exec.LookPath("trib-pack-" + name); err == nil && filepath.IsAbs(path) {
			programs = append(programs, path)
		}
	}
	return programs
}

func plan(ctx context.Context, program, command string) []adapter.PackCache {
	var answer adapter.PackAnswer
	request := adapter.PackRequest{Version: adapter.Version, Ask: "plan", Run: command}
	err := adapterexec.Ask(program, request, &answer, func(data []byte) ([]byte, error) {
		cmd := exec.CommandContext(ctx, program)
		cmd.WaitDelay = time.Second
		cmd.Stdin = bytes.NewReader(data)
		var output limited
		cmd.Stdout = &output
		if err := cmd.Run(); err != nil {
			return nil, err
		}
		return output.b.Bytes(), nil
	})
	if err != nil {
		return nil
	}
	return answer.Caches
}

type limited struct{ b bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	if l.b.Len()+len(p) > 16<<10 {
		return 0, errors.New("oversized plan")
	}
	return l.b.Write(p)
}

type seed struct {
	local     checkoutCache
	store     Store
	activity  Activity
	key, path string
}

func (s *seed) restore(ctx context.Context, store Store) {
	a := &s.activity
	// Checks run even on a hit. Never hold up a check waiting for another
	// check to finish just to seed a tool cache.
	lookup := context.WithValue(ctx, activityKey{}, a)
	var body io.ReadCloser
	var err error
	if r, ok := store.(remote); ok {
		body, err = r.request(lookup, "GET", s.key, nil)
	} else {
		body, err = store.Get(lookup, s.key)
	}
	switch {
	case err == nil:
		if unpack(body, s.path, s.key, a) == nil {
			a.Result, a.Reason = "hit", ""
		} else {
			a.Result, a.Reason = "fallback", "invalid"
		}
		body.Close()
	case errors.Is(err, errBuilding):
		a.Waited = false
	case !errors.Is(err, os.ErrNotExist):
		a.Result, a.Reason = "fallback", "unavailable"
	}
}

func prepare(ctx context.Context, stores stores, dir, command string, programs []string, cmd *exec.Cmd) []seed {
	var seeds []seed
	deadline, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	seen := map[string]bool{}
	for _, program := range programs {
		name := strings.TrimPrefix(filepath.Base(program), "trib-pack-")
		for _, c := range plan(deadline, program, command) {
			if _, ok := os.LookupEnv(c.Env); ok || seen[c.Env] || len(seeds) >= 8 {
				continue
			}
			seen[c.Env] = true
			root := filepath.Join(dir, c.Env)
			out := filepath.Join(root, c.Path)
			if err := os.MkdirAll(filepath.Dir(out), 0700); err != nil {
				continue
			}
			hash, _ := json.Marshal([]string{"cache-v1", runtime.GOOS, runtime.GOARCH, name, c.Key, c.Env, c.Path})
			s := seed{key: fmt.Sprintf("%x", sha256.Sum256(hash)), path: out, activity: Activity{Pack: name, Result: "miss", Reason: "cold"}}
			s.store = stores.exact
			a := &s.activity
			if c.Incremental && stores.current != nil {
				a.Incremental = true
				s.store = stores.current
			}
			start := time.Now()
			if a.Incremental {
				s.local = takeCache(dir, c.Env, s.path, s.key)
			}
			if s.local.warm {
				a.Result, a.Reason, a.Local = "hit", "", true
			} else {
				s.restore(ctx, s.store)
			}
			if a.Incremental && a.Result == "miss" && stores.previous != nil {
				s.restore(ctx, stores.previous)
				a.Previous = a.Result == "hit"
			}
			a.Lookup = time.Since(start).Milliseconds()
			if a.Result != "fallback" {
				cmd.Env = append(cmd.Env, c.Env+"="+root)
			}
			seeds = append(seeds, s)
		}
	}
	return seeds
}

func (s seed) collect(ctx context.Context, passed bool, report string) {
	a := s.activity
	defer func() { a.write(report) }()
	if !passed || a.Result == "fallback" {
		return
	}
	// Move the tool's private directory back only after a successful run.
	// An already warm checkout needs neither a download nor another upload.
	if a.Incremental {
		defer s.local.keep()
	}
	if a.Result != "miss" && !a.Previous {
		return
	}
	if _, err := os.Lstat(s.path); err != nil {
		a.Result, a.Reason = "fallback", "output"
		return
	}
	start := time.Now()
	defer func() { a.Upload = time.Since(start).Milliseconds() }()
	f, err := os.CreateTemp("", "trib-pack-")
	if err != nil {
		a.Result, a.Reason = "fallback", "output"
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if packTimed(f, s.path, s.key, 0) != nil {
		a.Result, a.Reason = "fallback", "output"
		return
	}
	a.Bytes, err = f.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil || s.store.Put(context.WithValue(ctx, activityKey{}, &a), s.key, f) != nil {
		a.Result, a.Reason = "fallback", "upload"
	}
}

// Some tools create read-only directories. Never follow links out of scratch.
func removeScratch(dir string) {
	if root, err := os.OpenRoot(dir); err == nil {
		_ = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = root.Chmod(path, 0700)
			}
			return nil
		})
		root.Close()
	}
	os.RemoveAll(dir)
}

// RunCheck executes the original command exactly once, with or without caches.
// It runs in a fresh child of the worker. Adapters and commands inherit no grant.
func RunCheck(ctx context.Context, command string, programs []string) int {
	address := os.Getenv(Address)
	stores := stores{exact: Open(address, os.Getenv(Token)), current: Open(address, os.Getenv(PackToken)), previous: Open(address, os.Getenv(PreviousToken))}
	report := os.Getenv(Report)
	for _, key := range []string{Address, Token, Password, Report, PackToken, PreviousToken} {
		os.Unsetenv(key)
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Env = os.Environ()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	var seeds []seed
	if stores.exact != nil {
		if dir, err := packScratch(); err == nil {
			defer removeScratch(dir)
			seeds = prepare(ctx, stores, dir, command, programs, cmd)
		}
	}
	err := cmd.Run()
	for _, s := range seeds {
		s.collect(ctx, err == nil, report)
	}
	if err == nil {
		return 0
	}
	if e, ok := errors.AsType[*exec.ExitError](err); ok {
		return e.ExitCode()
	}
	fmt.Fprintln(os.Stderr, err)
	return 1
}
