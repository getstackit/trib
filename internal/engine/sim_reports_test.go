package engine

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	cfg "github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/git"
)

// Only disposable clones with a known object layout write loose files.
func fixtureObjects(r Repo, newHash func() hash.Hash) objectStorage {
	if found, ok := parties.Load(r.Dir); ok {
		return &simReports{repo: r, party: found.(*party)}
	}
	if sessionFor(r) != nil {
		return &simReports{repo: r}
	}
	return gitObjectStorage(r, newHash)
}

type simReports struct {
	repo    Repo
	party   *party
	objects []simObject
}

type simObject struct {
	id   string
	name string
	data []byte
}

func (s *simReports) add(_ byte, name string, data, id []byte) {
	s.objects = append(s.objects, simObject{hex.EncodeToString(id), name, data})
}

func (s *simReports) store(ctx context.Context) error {
	if s.party != nil && s.party.dead.Load() {
		return errDead
	}
	dirs, ok := s.repo.gitDirs()
	if !ok {
		return errors.New("missing simulation object directory")
	}
	for _, obj := range s.objects {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := obj.write(filepath.Join(dirs.Common, "objects")); err != nil {
			return err
		}
	}
	return nil
}

// A pool can lose its large compression buffers between Git calls. Keep
// one writer across fixtures and release the lock before any file I/O.
var fixtureWriter, _ = zlib.NewWriterLevel(io.Discard, zlib.BestSpeed)
var fixtureWriterMu sync.Mutex

func (o simObject) compressed() []byte {
	fixtureWriterMu.Lock()
	defer fixtureWriterMu.Unlock()
	var buf bytes.Buffer
	z := fixtureWriter
	z.Reset(&buf)
	fmt.Fprintf(z, "%s %d\x00", o.name, len(o.data))
	z.Write(o.data)
	z.Close()
	z.Reset(io.Discard)
	return buf.Bytes()
}

// Link a complete file into place, just as copyObject does between clones.
// Other publishers can safely write the same immutable object concurrently.
func (o simObject) write(dir string) error {
	parent := filepath.Join(dir, o.id[:2])
	path := filepath.Join(parent, o.id[2:])
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "report-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(o.compressed())
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if err := os.Link(tmp.Name(), path); !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}

func TestSimulationObjectStorage(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r := Repo{Dir: t.TempDir()}
		if _, err := r.run("init", "-q", "--object-format="+format); err != nil {
			t.Fatal(err)
		}
		p := &party{repo: r}
		parties.Store(r.Dir, p)
		batch := objectBatch{repo: r}
		first := batch.commit("first", "one")
		last := batch.commit("last", "two", first)
		parties.Delete(r.Dir)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := batch.store(ctx); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if _, _, ok := r.object(first); ok {
			t.Fatal("canceled publication wrote objects")
		}
		done := make(chan error, 2)
		for range 2 {
			go func() { done <- batch.store(t.Context()) }()
		}
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
		if got, err := r.run("show", last+"^:"+reportFile); err != nil || got != "one" {
			t.Fatal(got, err)
		}
		if got, err := r.run("show", last+":"+reportFile); err != nil || got != "two" {
			t.Fatal(got, err)
		}
		if _, err := r.run("fsck", "--strict", last); err != nil {
			t.Fatal(err)
		}
		p.dead.Store(true)
		if err := batch.store(t.Context()); !errors.Is(err, errDead) {
			t.Fatal(err)
		}
	}
}

// Simulations create small trees of ordinary files. Let archive handle
// anything depending on attributes, other modes, or a missing object.
func (r Repo) simCode(id string) (code, bool) {
	if !isID(id) {
		_, id = r.resolve(id)
	}
	dirs, ok := r.gitDirs()
	if !ok {
		return nil, false
	}
	reader := git.ObjectReader{Dirs: dirs}
	defer reader.Close()
	c := code{}
	var visit func(string, string) bool
	visit = func(id, path string) bool {
		kind, data, ok := reader.Read(id)
		if !ok {
			return false
		}
		switch kind {
		case "commit":
			first, _, _ := strings.Cut(string(data), "\n")
			tree, ok := strings.CutPrefix(first, "tree ")
			return ok && visit(tree, path)
		case "tree":
			for len(data) > 0 {
				mode, name, raw, rest, ok := git.NextTreeEntry(data, len(id))
				if !ok || name == ".gitattributes" || mode != "100644" && mode != "40000" {
					return false
				}
				file := filepath.Join(path, name)
				if file != cfg.File && !visit(hex.EncodeToString(raw), file) {
					return false
				}
				data = rest
			}
		case "blob":
			c[filepath.ToSlash(path)] = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		default:
			return false
		}
		return true
	}
	return c, visit(id, "")
}

// TestMain fixes the author even when -c author.* is present. Only
// intercept TRIB's stdin commits in the disposable clones. Keep explicit
// dates (including earlierRequest), other identities and options on Git.
func (r Repo) fixtureCommit(cmd *exec.Cmd) (bool, error) {
	args := cmd.Args[1:]
	request := len(args) == 6 && slices.Equal(args[:3], []string{"-c", "commit.gpgSign=false", "commit-tree"}) &&
		args[4] == "-p" && isID(args[5]) && args[3] == args[5]+"^{tree}"
	if !request {
		if len(args) < 8 || args[6] != "commit-tree" || !isID(args[7]) {
			return false, nil
		}
		synthetic := slices.Equal(args[:6], []string{"-c", "user.name=trib", "-c", "user.email=" + tribAddress, "-c", "commit.gpgSign=false"})
		landing := slices.Equal(args[:3], []string{"-c", "commit.gpgSign=false", "-c"}) && strings.HasPrefix(args[3], "author.name=") &&
			args[4] == "-c" && strings.HasPrefix(args[5], "author.email=")
		if !synthetic && !landing {
			return false, nil
		}
	}
	_, simulated := parties.Load(r.Dir)
	if _, dated := requestDates.Load(r.Dir); dated || !simulated && sessionFor(r) == nil || !r.plainHistory() {
		return false, nil
	}
	env := cmd.Environ()
	value := func(key string) string {
		for _, line := range env {
			if v, ok := strings.CutPrefix(line, key+"="); ok {
				return v
			}
		}
		return ""
	}
	name, email := "trib", tribAddress
	if request {
		name, email = "t", "t@example.com"
	}
	if value("GIT_AUTHOR_NAME") != "t" || value("GIT_AUTHOR_EMAIL") != "t@example.com" ||
		value("GIT_COMMITTER_NAME") != name || value("GIT_COMMITTER_EMAIL") != email {
		return false, nil
	}
	now := time.Now()
	date := ""
	if simulated {
		now = now.UTC()
		date = fmt.Sprintf("@%d +0000", now.Unix())
	}
	if value("GIT_AUTHOR_DATE") != date || value("GIT_COMMITTER_DATE") != date {
		return false, nil
	}
	dirs, ok := r.gitDirs()
	if !ok {
		return false, nil
	}
	reader := git.ObjectReader{Dirs: dirs}
	defer reader.Close()
	var tree string
	var parents []string
	if request {
		kind, data, ok := reader.Read(args[5])
		if !ok || kind != "commit" {
			return false, nil
		}
		tree, _, ok = commitLinks(data)
		if !ok {
			return false, nil
		}
		parents = []string{args[5]}
	} else {
		tree = args[7]
		for i := 8; i < len(args); i += 2 {
			if args[i] != "-p" || i+1 == len(args) || slices.Contains(parents, args[i+1]) {
				return false, nil
			}
			if kind, _, ok := reader.Read(args[i+1]); !ok || kind != "commit" {
				return false, nil
			}
			parents = append(parents, args[i+1])
		}
	}
	if kind, _, ok := reader.Read(tree); !ok || kind != "tree" {
		return false, nil
	}
	var data bytes.Buffer
	fmt.Fprintln(&data, "tree", tree)
	for _, id := range parents {
		fmt.Fprintln(&data, "parent", id)
	}
	stamp := fmt.Sprintf("%d %s", now.Unix(), now.Format("-0700"))
	fmt.Fprintf(&data, "author t <t@example.com> %s\ncommitter %s <%s> %s\n\n", stamp, name, email, stamp)
	body, err := io.ReadAll(cmd.Stdin)
	if err != nil {
		return true, err
	}
	if !utf8.Valid(body) {
		cmd.Stdin = bytes.NewReader(body)
		return false, nil
	}
	data.Write(body)
	batch := objectBatch{repo: r}
	id := batch.add(1, "commit", data.Bytes())
	if err := batch.store(context.Background()); err != nil {
		return true, err
	}
	_, err = fmt.Fprintf(cmd.Stdout, "%x\n", id)
	return true, err
}

func TestSimulationCommitAndCodeMatchGit(t *testing.T) {
	synctest.Test(t, checkSimulationObjects)
}

func checkSimulationObjects(t *testing.T) {
	f := newSerialFixture(t)
	f.write("src/a/file", "one\ntwo\n")
	f.write("docs/blank", "")
	tree := f.git("write-tree")
	head := f.git("rev-parse", "HEAD")
	f.git("repack", "-ad")
	p := &party{repo: f.repo}
	parties.Store(f.repo.Dir, p)
	defer parties.Delete(f.repo.Dir)
	for _, args := range [][]string{
		{"-c", "commit.gpgSign=false", "-c", "author.name=person", "-c", "author.email=other@example.com", "commit-tree", tree, "-p", head},
		{"-c", "commit.gpgSign=false", "commit-tree", head + "^{tree}", "-p", head},
	} {
		for _, message := range []string{"title", "title\n\nbody\n"} {
			cmd := exec.Command("git", args...)
			cmd.Dir = f.repo.Dir
			if len(args) > 6 {
				cmd.Env = append(os.Environ(), "GIT_COMMITTER_NAME=trib", "GIT_COMMITTER_EMAIL="+tribAddress)
			}
			onTime(cmd)
			cmd.Stdin = strings.NewReader(message)
			var out bytes.Buffer
			cmd.Stdout = &out
			if handled, err := p.repo.fixtureCommit(cmd); !handled || err != nil {
				t.Fatal(handled, err)
			}
			id := strings.TrimSpace(out.String())
			cmd.Stdin, cmd.Stdout = strings.NewReader(message), nil
			want, err := cmd.Output()
			if err != nil || id != strings.TrimSpace(string(want)) {
				t.Fatalf("got %s, want %s (%v)", id, want, err)
			}
			if got, ok := f.repo.simCode(id); !ok || !reflect.DeepEqual(got, p.archive(id)) {
				t.Fatal("code differs from git archive", got)
			}
		}
	}
}

func TestFixtureCommitMatchesGit(t *testing.T) {
	a, _ := twoMachines(t)
	head := a.git("rev-parse", "HEAD")
	tree := a.git("rev-parse", "HEAD^{tree}")
	const body = "title\n\nbody\n"
	args := []string{"-c", "commit.gpgSign=false", "-c", "author.name=t", "-c", "author.email=t@example.com", "commit-tree", tree, "-p", head}
	cmd := exec.Command("git", args...)
	cmd.Dir = a.repo.Dir
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_NAME=trib", "GIT_COMMITTER_EMAIL="+tribAddress)
	cmd.Stdin = strings.NewReader(body)
	var out bytes.Buffer
	cmd.Stdout = &out
	if handled, err := a.repo.fixtureCommit(cmd); !handled || err != nil {
		t.Fatal(handled, err)
	}
	id := strings.TrimSpace(out.String())
	c, ok := a.repo.localCommit(id)
	if !ok {
		t.Fatal("missing commit")
	}
	stamp := c.committed.Format(time.RFC3339)
	cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
	cmd.Stdin, cmd.Stdout = strings.NewReader(body), nil
	if handled, _ := a.repo.fixtureCommit(cmd); handled {
		t.Fatal("ignored custom dates")
	}
	want, err := cmd.Output()
	if err != nil || id != strings.TrimSpace(string(want)) {
		t.Fatalf("got %s, want %s (%v)", id, want, err)
	}
	a.earlierRequest()
	request, err := a.repo.emptyCommit(t.Context(), head, body)
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := a.repo.localCommit(request); !ok || time.Since(c.committed) < time.Minute {
		t.Fatal("lost earlier request date")
	}
}
