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
	var buf bytes.Buffer
	z := compressors.Get().(*zlib.Writer)
	z.Reset(&buf)
	fmt.Fprintf(z, "%s %d\x00", o.name, len(o.data))
	z.Write(o.data)
	z.Close()
	compressors.Put(z)
	_, err = tmp.Write(buf.Bytes())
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

// Only the simulator controls both identities and the clock. TestMain's
// author environment takes precedence over -c author.* and user.*. Keep
// revision expressions, duplicate parents and unknown options on Git.
func (p *party) commitTree(cmd *exec.Cmd) (bool, error) {
	args := cmd.Args[1:]
	if len(args) < 8 || args[6] != "commit-tree" || !isID(args[7]) {
		return false, nil
	}
	synthetic := slices.Equal(args[:6], []string{"-c", "user.name=trib", "-c", "user.email=" + tribAddress, "-c", "commit.gpgSign=false"})
	landing := slices.Equal(args[:3], []string{"-c", "commit.gpgSign=false", "-c"}) && strings.HasPrefix(args[3], "author.name=") &&
		args[4] == "-c" && strings.HasPrefix(args[5], "author.email=")
	if !synthetic && !landing {
		return false, nil
	}
	if os.Getenv("GIT_AUTHOR_NAME") != "t" || os.Getenv("GIT_AUTHOR_EMAIL") != "t@example.com" ||
		!slices.Contains(cmd.Env, "GIT_COMMITTER_NAME=trib") || !slices.Contains(cmd.Env, "GIT_COMMITTER_EMAIL="+tribAddress) {
		return false, nil
	}
	if kind, _, ok := p.repo.object(args[7]); !ok || kind != "tree" {
		return false, nil
	}
	var data bytes.Buffer
	fmt.Fprintln(&data, "tree", args[7])
	for i := 8; i < len(args); i += 2 {
		if args[i] != "-p" || i+1 == len(args) || slices.Contains(args[8:i], args[i+1]) {
			return false, nil
		}
		if kind, _, ok := p.repo.object(args[i+1]); !ok || kind != "commit" {
			return false, nil
		}
		fmt.Fprintln(&data, "parent", args[i+1])
	}
	now := time.Now().Unix()
	fmt.Fprintf(&data, "author t <t@example.com> %d +0000\ncommitter trib <%s> %d +0000\n\n", now, tribAddress, now)
	body, err := io.ReadAll(cmd.Stdin)
	if err != nil {
		return true, err
	}
	if !utf8.Valid(body) {
		cmd.Stdin = bytes.NewReader(body)
		return false, nil
	}
	data.Write(body)
	batch := objectBatch{repo: p.repo}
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
	p := &party{repo: f.repo}
	parties.Store(f.repo.Dir, p)
	defer parties.Delete(f.repo.Dir)
	for _, message := range []string{"title", "title\n\nbody\n"} {
		args := []string{"-c", "commit.gpgSign=false", "-c", "author.name=person", "-c", "author.email=other@example.com", "commit-tree", tree, "-p", head}
		cmd := exec.Command("git", args...)
		cmd.Dir = f.repo.Dir
		cmd.Env = append(os.Environ(), "GIT_COMMITTER_NAME=trib", "GIT_COMMITTER_EMAIL="+tribAddress)
		onTime(cmd)
		cmd.Stdin = strings.NewReader(message)
		var out bytes.Buffer
		cmd.Stdout = &out
		if handled, err := p.commitTree(cmd); !handled || err != nil {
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
