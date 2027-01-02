package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/git"
)

// One private book across clones and linked worktrees. Only a successful
// local push supplies an address. In particular TRIB_SESSION is not a
// credential for sending instructions to a Codex thread.
type agentBook struct {
	Codex   string
	Stopped bool
	Work    map[engine.RequestID]subscription
}

type subscription struct {
	engine.AgentHandover
	Repo      string
	Done      time.Time
	Attempted bool
	Note      string
}

type agentHome string

func userAgents() (agentHome, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return agentHome(filepath.Join(base, "trib", "agent")), nil
}

func (h agentHome) file(name string) string { return filepath.Join(string(h), name) }

// Keep the lock on the directory, so replacing the book is atomic. Never
// wait for a fetch or a session to start while holding it.
func (h agentHome) withBook(f func(*agentBook) error) error {
	if err := os.MkdirAll(string(h), 0700); err != nil {
		return err
	}
	info, err := os.Lstat(string(h))
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errors.New("the TRIB agent directory must be private and owned by this user")
	}
	lock, err := os.Open(string(h))
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	var b agentBook
	path := h.file("state.json")
	data, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(data, &b); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if b.Work == nil {
		b.Work = map[engine.RequestID]subscription{}
	}
	if err = f(&b); err != nil {
		return err
	}
	next, err := json.Marshal(b)
	if err != nil || string(data) == string(next) {
		return err
	}
	tmp, err := os.CreateTemp(string(h), "state-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(next)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// nil means another process holds the lifetime lock. A crash releases it.
func (h agentHome) acquire() (*os.File, error) {
	f, err := os.OpenFile(h.file("listener.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil
		}
		return nil, err
	}
	return f, nil
}

func (b *agentBook) active() bool {
	for _, w := range b.Work {
		if w.Done.IsZero() {
			return true
		}
	}
	return false
}

// A check can inherit a submitting session when it runs locally.
func automaticListener() bool {
	return os.Getenv("TRIB_AGENT_LISTENER") != "off" && os.Getenv(engine.SlotVariable) == ""
}

func restartAgent() {
	if !automaticListener() {
		return
	}
	h, err := userAgents()
	if err != nil {
		return
	}
	if _, err = os.Stat(h.file("state.json")); err != nil {
		return
	}
	if err = h.ensure(); err != nil {
		fmt.Fprintln(os.Stderr, "trib: agent listener:", err)
	}
}

func (h agentHome) ensure() error {
	return h.withBook(func(b *agentBook) error {
		if b.Stopped || !b.active() {
			return nil
		}
		lock, err := h.acquire()
		if err != nil || lock == nil {
			return err
		}
		defer lock.Close()
		self, err := os.Executable()
		if err != nil {
			return err
		}
		cmd := exec.Command(self, "agent", "listen")
		cmd.Dir = string(h)
		cmd.Env = listenerEnv()
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	})
}

// Don't retain the submitter's thread, worktree-specific Git variables,
// project configuration, or credentials from arbitrary environment variables.
func listenerEnv() []string {
	var env []string
	for _, key := range []string{"HOME", "USER", "LOGNAME", "LANG", "TMPDIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR", "SSH_AUTH_SOCK", "DBUS_SESSION_BUS_ADDRESS", "CODEX_HOME"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	var paths []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(p) {
			paths = append(paths, p)
		}
	}
	return append(env, "PATH="+strings.Join(paths, string(os.PathListSeparator)), "GIT_TERMINAL_PROMPT=0")
}

func agentRepo(ctx context.Context, dir string) (string, error) {
	repo := git.Repository{Dir: dir}
	dirs, ok := repo.Directories(ctx)
	if !ok {
		return "", errors.New("cannot identify Git directory")
	}
	remote, err := repo.Run(ctx, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(dirs.Common+"\x00"+remote))), nil
}

var threadID = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func followHandover(a engine.AgentHandover) {
	if !automaticListener() {
		return
	}
	if a.Agent.Name == "codex" && (!threadID.MatchString(a.Agent.Session) || a.Agent.Session != os.Getenv("CODEX_THREAD_ID")) {
		return
	}
	h, err := userAgents()
	if err == nil {
		err = h.register(a)
	}
	if err == nil {
		err = h.ensure()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "trib: submitted, but couldn't listen for returns:", err)
	}
}

func (h agentHome) register(a engine.AgentHandover) error {
	repo, err := agentRepo(context.Background(), a.Dir)
	if err != nil {
		return err
	}
	return h.withBook(func(b *agentBook) error {
		for id, w := range b.Work {
			if !w.Done.IsZero() && time.Since(w.Done) > 24*time.Hour {
				delete(b.Work, id)
			}
		}
		if _, ok := b.Work[a.ID]; !ok {
			b.Work[a.ID] = subscription{AgentHandover: a, Repo: repo}
			b.Stopped = false
		}
		return nil
	})
}
