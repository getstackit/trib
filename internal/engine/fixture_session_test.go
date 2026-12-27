package engine

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// The two disposable clones and their bare origin can use the simulator's
// object writer and keep one Git process for independent ref transactions.
// Leave standalone pack tests, modified repositories and hooks on real Git.
type fixtureSession struct {
	config string
	refs   simRefWriter
}

var fixtureSessions sync.Map // directory -> *fixtureSession

func shareGit(t testing.TB, r Repo) {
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

// Switching to a branch off origin adds these tracking entries. They
// don't change how the session writes objects or updates refs. Require
// the original config verbatim and accept only these appended sections.
var trackingSections = regexp.MustCompile(`^(?:\[branch "[a-zA-Z0-9_./-]+"\]\n\tremote = origin\n\tmerge = refs/heads/[a-zA-Z0-9_./-]+\n)*$`)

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
	config, ok := dirs.Shared("config")
	extra, prefix := strings.CutPrefix(config, s.config)
	if !ok || !prefix || extra != "" && !trackingSections.MatchString(extra) {
		return nil
	}
	return s
}

// A walk can otherwise read heads before a push and requests after it.
// The watcher would discard the new request as stale. Hold the writer's
// lock only while reading the refs, never during object transfer.
func fixtureRefs(remote Repo, under ...string) (git.RefSnapshot, bool) {
	if value, ok := fixtureSessions.Load(remote.Dir); ok {
		w := &value.(*fixtureSession).refs
		w.mu.Lock()
		defer w.mu.Unlock()
	}
	return remote.refs(under...)
}

// Only translate literal IDs and simple ref names. In particular an
// omitted old ID means force, while an explicit empty one means create.
var fixtureRefName = regexp.MustCompile(`^refs/(trib|tags)/[a-zA-Z0-9_./-]+$`)

func singleRefInput(args []string) string {
	if len(args) != 2 && len(args) != 3 || !fixtureRefName.MatchString(args[0]) || !isID(args[1]) {
		return ""
	}
	u := git.RefUpdate{Ref: git.Ref(args[0]), New: args[1], Mode: git.Force}
	if len(args) == 3 {
		if args[2] != "" && !isID(args[2]) {
			return ""
		}
		u.Mode, u.Old = git.WithLease, args[2]
	}
	return git.Transaction{u}.UpdateRefInput()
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

func TestFixtureMirrorSeesWholeSubmission(t *testing.T) {
	a, _ := twoMachines(t)
	remote, ok := plainOrigin(a.repo)
	if !ok {
		t.Fatal("missing bare origin")
	}
	id := a.git("rev-parse", "HEAD")
	const request = "refs/trib/requests/main/task"
	create := "create refs/heads/task " + id + "\ncreate " + request + " " + id + "\n"
	remove := "delete refs/heads/task\ndelete " + request + "\n"
	done := make(chan error, 1)
	go func() {
		for range 20 {
			for _, tx := range []string{create, remove} {
				if err := remote.updateRefs(tx); err != nil {
					done <- err
					return
				}
			}
		}
		done <- nil
	}()
	args := fetchArgs("main", protocol.FetchRefspecs())
	for range 40 {
		updates, _, ok := planFetch(a.repo, args[1:], true)
		if !ok || updates[request] != updates[protocol.Branches+"task"] {
			t.Errorf("mirror saw only part of a submission: %v", updates)
			break
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestFixtureRefWriterFollowsTrackingBranches(t *testing.T) {
	a, _ := twoMachines(t)
	a.git("switch", "-qc", "feature", "--track", "origin/main")
	s := sessionFor(a.repo)
	if s == nil {
		t.Fatal("lost session after adding a tracking branch")
	}
	head := a.git("rev-parse", "HEAD")
	const tag = "refs/tags/confidence/test"
	a.git("update-ref", tag, head, "")
	cmd := s.refs.cmd
	next := a.more("new")
	a.git("update-ref", tag, next, head)
	a.git("update-ref", "refs/trib/progress", head)
	a.git("update-ref", "refs/trib/progress", next)
	if cmd == nil || cmd != s.refs.cmd {
		t.Fatal("started another Git process")
	}
	if _, err := a.repo.run("update-ref", tag, head, ""); err == nil {
		t.Fatal("recreated an existing tag")
	}
	if _, err := a.repo.run("update-ref", tag, head, head); err == nil {
		t.Fatal("ignored stale lease")
	}
	if got := a.git("rev-parse", tag); got != next {
		t.Fatal(got)
	}
	if got := a.git("rev-parse", "refs/trib/progress"); got != next {
		t.Fatal(got)
	}
	a.git("config", "branch.feature.rebase", "true")
	if sessionFor(a.repo) != nil {
		t.Fatal("accepted extra config")
	}
	for _, args := range [][]string{{tag, "HEAD"}, {tag, head, "old"}, {"-d", tag}, {"refs/trib/name\ncommit", head}} {
		if singleRefInput(args) != "" {
			t.Fatal(args)
		}
	}
}

func BenchmarkFixtureRefWriter(b *testing.B) {
	r, tree := selectionTree(b, "sha1")
	other, err := r.run("rev-parse", tree+":other")
	if err != nil {
		b.Fatal(err)
	}
	ids := [2]string{tree, other}
	const ref = "refs/trib/report"
	for _, method := range []string{"process", "session"} {
		b.Run(method, func(b *testing.B) {
			var writer simRefWriter
			defer writer.close()
			for i := 0; b.Loop(); i++ {
				id := ids[i%2]
				var err error
				if method == "process" {
					_, err = r.run("update-ref", ref, id)
				} else {
					input := singleRefInput([]string{ref, id})
					err = writer.update(nil, r.Dir, nil, input)
				}
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
