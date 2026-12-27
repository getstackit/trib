package engine

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The two disposable clones and their bare origin can use the simulator's
// object writer and keep one Git process for independent ref transactions.
// Leave standalone pack tests, modified repositories and hooks on real Git.
type fixtureSession struct {
	config string
	refs   simRefWriter
}

var fixtureSessions sync.Map // directory -> *fixtureSession

func shareGit(t *testing.T, r Repo) {
	t.Helper()
	config, ok := r.shared("config")
	if !ok {
		t.Fatal("cannot read fixture config")
	}
	session := &fixtureSession{config: config}
	fixtureSessions.Store(r.Dir, session)
	t.Cleanup(func() {
		fixtureSessions.Delete(r.Dir)
		session.refs.close()
	})
}

func sessionFor(r Repo) *fixtureSession {
	value, ok := fixtureSessions.Load(r.Dir)
	if !ok {
		return nil
	}
	s := value.(*fixtureSession)
	dirs, ok := r.gitDirs()
	if !ok {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dirs.Common, "hooks")); !os.IsNotExist(err) {
		return nil
	}
	if config, ok := dirs.Shared("config"); !ok || config != s.config {
		return nil
	}
	return s
}

func (s *fixtureSession) update(cmd *exec.Cmd, run func(*exec.Cmd) error) error {
	input, err := io.ReadAll(cmd.Stdin)
	if err != nil {
		return err
	}
	text := string(input)
	for line := range strings.Lines(text) {
		verb, _, _ := strings.Cut(line, " ")
		if !strings.HasSuffix(line, "\n") || verb != "update" && verb != "delete" && verb != "create" {
			cmd.Stdin = strings.NewReader(text)
			return run(cmd)
		}
	}
	return s.refs.update(nil, cmd.Dir, cmd.Env, text)
}

func TestSharedFixtureTransactions(t *testing.T) {
	a, _ := twoMachines(t)
	s := sessionFor(a.repo)
	if s == nil {
		t.Fatal("no shared Git session")
	}
	head := a.git("rev-parse", "HEAD")
	create := "create refs/trib/first " + head + "\n"
	if err := a.repo.updateRefs(create); err != nil {
		t.Fatal(err)
	}
	first := s.refs.cmd
	if err := a.repo.updateRefs("create refs/trib/second " + head + "\n"); err != nil || first == nil || s.refs.cmd != first {
		t.Fatal("didn't reuse Git", err)
	}
	if err := a.repo.updateRefs("delete refs/trib/second\n" + create); err == nil {
		t.Fatal("accepted a stale lease")
	}
	if id, err := a.repo.ref("refs/trib/second"); err != nil || id != head {
		t.Fatal("partial transaction", id, err)
	}
	if err := a.repo.updateRefs("delete refs/trib/second\n"); err != nil {
		t.Fatal(err)
	}
	before := gitRuns(a.repo.Dir)
	id, err := a.repo.addReport(t.Context(), "body")
	if err != nil || gitRuns(a.repo.Dir) != before || a.git("show", id+":"+reportFile) != "body" {
		t.Fatal("didn't store a readable loose report", err)
	}
	a.git("config", "core.logallrefupdates", "false")
	if sessionFor(a.repo) != nil {
		t.Fatal("didn't leave custom config to Git")
	}
	before = gitRuns(a.repo.Dir)
	if _, err := a.repo.addReport(t.Context(), "other"); err != nil || gitRuns(a.repo.Dir) != before+1 {
		t.Fatal("didn't use Git for a custom repository", err)
	}
}
