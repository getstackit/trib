package engine

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/format/index"
	"golang.org/x/sys/unix"

	"github.com/getstackit/trib/internal/git"
)

func fixtureStat(e *index.Entry, path string) error {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return err
	}
	e.CreatedAt, e.ModifiedAt = time.Unix(st.Ctim.Unix()), time.Unix(st.Mtim.Unix())
	e.Dev, e.Inode, e.UID, e.GID = uint32(st.Dev), uint32(st.Ino), st.Uid, st.Gid
	return nil
}

func fixtureLocal(r Repo) *Local {
	l := newLocal(r, 2)
	l.populate = r.populateFixture
	return l
}

// Only the fixture's plain, flat trees need no checkout conversions.
// Read all objects before touching the empty checkout so
// unsupported entries and object misses can still go through Git.
func (r Repo) populateFixture(dir, admin, commit string) (bool, error) {
	if !isID(commit) || !r.plainHistory() {
		return false, nil
	}
	dirs, ok := r.gitDirs()
	if !ok {
		return false, nil
	}
	if _, err := os.Lstat(filepath.Join(dirs.Common, "info", "attributes")); !os.IsNotExist(err) {
		return false, nil
	}
	config, ok := dirs.Shared("config")
	if !ok {
		return false, nil
	}
	config = strings.ToLower(config)
	for _, key := range []string{"autocrlf", "attributesfile", "include", "sparsecheckout"} {
		if strings.Contains(config, key) {
			return false, nil
		}
	}
	reader := git.ObjectReader{Dirs: dirs}
	defer reader.Close()
	kind, raw, ok := reader.Read(commit)
	if !ok || kind != "commit" {
		return false, nil
	}
	tree, _, ok := commitLinks(raw)
	if !ok {
		return false, nil
	}
	kind, raw, ok = reader.Read(tree)
	if !ok || kind != "tree" {
		return false, nil
	}
	idx := index.Index{Version: 2}
	var contents [][]byte
	for len(raw) > 0 {
		mode, name, id, rest, ok := git.NextTreeEntry(raw, len(commit))
		if !ok || mode != "100644" || !filepath.IsLocal(name) || name == "." || strings.EqualFold(name, ".git") || strings.EqualFold(name, ".gitattributes") {
			return false, nil
		}
		kind, data, ok := reader.Read(hex.EncodeToString(id))
		if !ok || kind != "blob" {
			return false, nil
		}
		hash, ok := plumbing.FromBytes(id)
		if !ok {
			return false, nil
		}
		idx.Entries = append(idx.Entries, &index.Entry{Name: name, Hash: hash, Size: uint32(len(data)), Mode: filemode.Regular})
		contents = append(contents, data)
		raw = rest
	}
	var buf bytes.Buffer
	newHash := sha1.New
	if len(commit) == 64 {
		newHash = sha256.New
	}
	for i, e := range idx.Entries {
		path := filepath.Join(dir, e.Name)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return false, err
		}
		_, err = file.Write(contents[i])
		if closeErr := file.Close(); err != nil || closeErr != nil {
			return false, errors.Join(err, closeErr)
		}
		// Without stat data the next reset rewrites even unchanged files.
		if err := fixtureStat(e, path); err != nil {
			return false, err
		}
	}
	if err := index.NewEncoder(&buf, newHash()).Encode(&idx); err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(admin, "ORIG_HEAD"), []byte(commit+"\n"), 0644); err != nil {
		return false, err
	}
	return true, os.WriteFile(filepath.Join(admin, "index"), buf.Bytes(), 0644)
}

func TestFixtureResetMatchesGit(t *testing.T) {
	f := newFixture(t)
	f.write("one", "text\n")
	f.write("two", "\x00binary\n")
	f.git("commit", "-qm", "files")
	f.git("gc", "--quiet")
	head := f.git("rev-parse", "HEAD")
	l := fixtureLocal(f.repo)
	var populated bool
	l.populate = func(dir, admin, commit string) (bool, error) {
		done, err := f.repo.populateFixture(dir, admin, commit)
		populated = done
		return done, err
	}
	k, err := l.keep(t.Context(), CheckJob{Check: "fixture", Command: "true", Commit: head})
	if err != nil {
		t.Fatal(err)
	}
	defer k.release(false)
	if !populated {
		t.Fatal("fell back to Git for a plain fixture")
	}
	r := Repo{Dir: k.dir}
	for _, args := range [][]string{{"write-tree"}, {"status", "--porcelain"}, {"ls-files", "--stage"}} {
		if got, err := r.run(args...); err != nil || got != f.git(args...) {
			t.Fatalf("%v: %q, %v", args, got, err)
		}
	}
	if got, err := r.run("rev-parse", "ORIG_HEAD"); err != nil || got != head {
		t.Fatal(got, err)
	}
	for _, name := range []string{"one", "two", "trib.yaml"} {
		want, err := os.ReadFile(filepath.Join(f.repo.Dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(filepath.Join(k.dir, name)); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: %q, %v", name, got, err)
		}
	}
	f.write(".gitattributes", "one text eol=crlf\n")
	f.git("commit", "-qm", "attributes")
	dir := filepath.Join(t.TempDir(), "check")
	populated = false
	remove, err := l.checkout(t.Context(), dir, f.git("rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	if got, err := os.ReadFile(filepath.Join(dir, "one")); populated || err != nil || string(got) != "text\r\n" {
		t.Fatalf("attributes handled natively %t, got %q, %v", populated, got, err)
	}
}

// Only the empty fixture template has this fixed layout and identity.
// Each test needs its own log path in trib.yaml, hence its own first commit.
func firstCheckout(ctx context.Context, r Repo, settings []byte) error {
	const name = "trib.yaml"
	if err := os.WriteFile(filepath.Join(r.Dir, name), settings, 0644); err != nil {
		return err
	}
	batch, ok := checkoutBatch(r)
	if !ok {
		return fmt.Errorf("cannot read fixture config")
	}
	blob := batch.add(3, "blob", settings)
	tree := batch.add(2, "tree", append([]byte("100644 "+name+"\x00"), blob...))
	now := time.Now()
	who := fmt.Sprintf("t <t@example.com> %d %s", now.Unix(), now.Format("-0700"))
	commit := batch.add(1, "commit", fmt.Appendf(nil, "tree %x\nauthor %s\ncommitter %s\n\nfirst\n", tree, who, who))
	if err := batch.store(ctx); err != nil {
		return err
	}
	var data bytes.Buffer
	id, _ := plumbing.FromBytes(blob)
	entry := &index.Entry{Name: name, Hash: id, Mode: filemode.Regular, Size: uint32(len(settings))}
	if err := fixtureStat(entry, filepath.Join(r.Dir, name)); err != nil {
		return err
	}
	if err := index.NewEncoder(&data, batch.newHash()).Encode(&index.Index{Version: 2, Entries: []*index.Entry{entry}}); err != nil {
		return err
	}
	dir := filepath.Join(r.Dir, ".git")
	if err := os.WriteFile(filepath.Join(dir, "index"), data.Bytes(), 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "refs", "heads", "main"), fmt.Appendf(nil, "%x\n", commit), 0644)
}

func checkoutBatch(r Repo) (objectBatch, bool) {
	config, ok := r.shared("config")
	newHash := sha1.New
	if usesSHA256.MatchString(config) {
		newHash = sha256.New
	}
	return objectBatch{repo: r, newHash: newHash, storage: &simReports{repo: r}}, ok
}

// Each ancestor can change how Git stages this path.
func plainFixturePath(dir, name string) bool {
	if !fs.ValidPath(name) || name == "." {
		return false
	}
	for {
		part, rest, more := strings.Cut(name, "/")
		if strings.EqualFold(part, ".git") {
			return false
		}
		if !more {
			return true
		}
		dir = filepath.Join(dir, part)
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return false
		}
		for _, special := range []string{".git", ".gitignore", ".gitattributes"} {
			if _, err := os.Lstat(filepath.Join(dir, special)); !os.IsNotExist(err) {
				return false
			}
		}
		name = rest
	}
}

// stageFixture replaces a single file in a plain fixture's index.
// In simulated clones (name == "") the client owns the whole checkout:
// stage its regular files and drop deleted ones in the same index write.
// Leave merges, attributes, ignored paths and unusual indexes to Git.
func stageFixture(r Repo, name string) bool {
	if os.Getenv("GIT_INDEX_FILE") != "" {
		return false
	}
	if name != "" && !plainFixturePath(r.Dir, name) {
		return false
	}
	batch, ok := checkoutBatch(r)
	if !ok {
		return false
	}
	for _, special := range []string{".gitignore", ".gitattributes", ".git/info/attributes", ".git/info/exclude", ".git/MERGE_HEAD"} {
		if _, err := os.Lstat(filepath.Join(r.Dir, special)); !os.IsNotExist(err) {
			return false
		}
	}
	path := filepath.Join(r.Dir, ".git", "index")
	lock, err := os.OpenFile(path+".lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return false
	}
	published := false
	defer func() {
		if !published {
			lock.Close()
			os.Remove(lock.Name())
		}
	}()
	data, err := os.ReadFile(path)
	var idx index.Index
	if name == "" && os.IsNotExist(err) {
		// The simulator's initial clone has no commit or index yet.
		idx.Version = 2
	} else if err != nil || index.NewDecoder(bytes.NewReader(data), batch.newHash()).Decode(&idx) != nil ||
		idx.Version != 2 || idx.ResolveUndo != nil {
		return false
	}
	for _, e := range idx.Entries {
		if e.Stage != 0 || e.IntentToAdd || e.SkipWorktree || strings.HasPrefix(e.Name, name+"/") || strings.HasPrefix(name, e.Name+"/") {
			return false
		}
	}
	add := func(file string) error {
		at := filepath.Join(r.Dir, file)
		info, err := os.Lstat(at)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 != 0 {
			return fs.ErrInvalid
		}
		e, err := idx.Add(file)
		if err != nil {
			return err
		}
		if err := fixtureStat(e, at); err != nil {
			return err
		}
		data, err := os.ReadFile(at)
		if err != nil {
			return err
		}
		e.Hash, _ = plumbing.FromBytes(batch.add(3, "blob", data))
		e.Mode, e.Size = filemode.Regular, uint32(len(data))
		return nil
	}
	if name != "" {
		idx.Remove(name)
		err = add(name)
	} else {
		idx.Entries = nil
		err = filepath.WalkDir(r.Dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == filepath.Join(r.Dir, ".git") {
				return fs.SkipDir
			}
			if d.IsDir() {
				return nil
			}
			if d.Name() == ".gitignore" || d.Name() == ".gitattributes" {
				return fs.ErrInvalid
			}
			return add(strings.TrimPrefix(path, r.Dir+string(filepath.Separator)))
		})
	}
	if err != nil || batch.store(context.Background()) != nil {
		return false
	}
	var buf bytes.Buffer
	if index.NewEncoder(&buf, batch.newHash()).Encode(&idx) != nil {
		return false
	}
	if _, err := lock.Write(buf.Bytes()); err != nil || lock.Close() != nil {
		return false
	}
	published = os.Rename(lock.Name(), path) == nil
	return published
}

func TestFirstCheckoutMatchesGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r := Repo{Dir: t.TempDir()}
		if _, err := r.run("init", "-q", "--initial-branch=main", "--template=", "--object-format="+format); err != nil {
			t.Fatal(err)
		}
		before := gitRuns(r.Dir)
		if err := firstCheckout(t.Context(), r, []byte("settings\n")); err != nil || gitRuns(r.Dir) != before {
			t.Fatal("initial checkout", err)
		}
		run := func(args ...string) string {
			t.Helper()
			out, err := r.run(args...)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		if run("status", "--porcelain") != "" || run("write-tree") != run("rev-parse", "HEAD^{tree}") {
			t.Fatal("index or checkout differs from HEAD")
		}
		head := run("rev-parse", "HEAD")
		when := run("show", "-s", "--format=%cI", head)
		want, err := r.commands().RunEnv(t.Context(), []string{"GIT_AUTHOR_DATE=" + when, "GIT_COMMITTER_DATE=" + when}, "first\n", "commit-tree", "HEAD^{tree}")
		if err != nil || head != want {
			t.Fatal("initial commit differs", head, want, err)
		}
		run("fsck", "--strict")
	}
}

func BenchmarkFirstCheckout(b *testing.B) {
	for _, method := range []string{"git", "native"} {
		b.Run(method, func(b *testing.B) {
			contents := []byte("checks: {}\n")
			for b.Loop() {
				b.StopTimer()
				r := Repo{Dir: b.TempDir()}
				if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				if method == "native" {
					if err := firstCheckout(b.Context(), r, contents); err != nil {
						b.Fatal(err)
					}
				} else {
					if err := os.WriteFile(filepath.Join(r.Dir, "trib.yaml"), contents, 0644); err != nil {
						b.Fatal(err)
					}
					if _, err := r.run("add", "trib.yaml"); err != nil {
						b.Fatal(err)
					}
					if _, err := r.run("commit", "-qm", "first"); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func TestFixtureStagingMatchesGit(t *testing.T) {
	f := newFixture(t)
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(f.repo.Dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name string, args ...string) {
		t.Helper()
		other := f.again()
		if !stageFixture(f.repo, name) {
			t.Fatal("unexpected fallback", name)
		}
		other.git(append([]string{"add"}, args...)...)
		if got, want := f.git("write-tree"), other.git("write-tree"); got != want {
			t.Fatalf("staging %q gave %s, want %s", name, got, want)
		}
	}
	write("trib.yaml", "unstaged\n")
	write("src/a", "nested\n")
	check("src/a", "src/a")
	write("src/a", "changed")
	check("src/a", "src/a")
	write("src/lib/src/x", "deep")
	check("src/lib/src/x", "src/lib/src/x")
	write("one", "first\n")
	check("one", "one")
	write("one", "second\n")
	check("one", "one")
	check("", "--all")
	if err := os.Remove(filepath.Join(f.repo.Dir, "one")); err != nil {
		t.Fatal(err)
	}
	check("", "--all")
	write(".git/index.lock", "busy")
	if stageFixture(f.repo, "") {
		t.Fatal("ignored another writer")
	}
	if err := os.Remove(filepath.Join(f.repo.Dir, ".git/index.lock")); err != nil {
		t.Fatal(err)
	}
	for _, special := range []string{".gitignore", ".gitattributes", ".git"} {
		write("src/"+special, "custom")
		if stageFixture(f.repo, "src/lib/src/x") {
			t.Fatal("ignored", special)
		}
		if err := os.Remove(filepath.Join(f.repo.Dir, "src", special)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("src", filepath.Join(f.repo.Dir, "link")); err != nil {
		t.Fatal(err)
	}
	if stageFixture(f.repo, "link/a") || stageFixture(f.repo, "src/../one") {
		t.Fatal("unsafe path")
	}
	write(".gitattributes", "* text\n")
	if stageFixture(f.repo, "trib.yaml") {
		t.Fatal("ignored attributes")
	}
}

func BenchmarkFixtureStaging(b *testing.B) {
	for _, file := range []string{"file", "src/lib/file"} {
		b.Run(file, func(b *testing.B) { benchmarkStageFile(b, file) })
	}
}
func benchmarkStageFile(b *testing.B, file string) {
	for _, method := range []string{"git", "native"} {
		b.Run(method, func(b *testing.B) {
			r := Repo{Dir: b.TempDir()}
			if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
				b.Fatal(err)
			}
			if err := firstCheckout(b.Context(), r, []byte("settings")); err != nil {
				b.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(r.Dir, filepath.Dir(file)), 0755); err != nil {
				b.Fatal(err)
			}
			for i := 0; b.Loop(); i++ {
				if err := os.WriteFile(filepath.Join(r.Dir, file), fmt.Appendf(nil, "change %d\n", i), 0644); err != nil {
					b.Fatal(err)
				}
				if method == "git" {
					if _, err := r.run("add", file); err != nil {
						b.Fatal(err)
					}
				} else if !stageFixture(r, file) {
					b.Fatal("staging failed")
				}
			}
		})
	}
}

func TestSimulationCloneStagesWithoutGit(t *testing.T) {
	w := &world{dir: t.TempDir(), t: t}
	w.setUp(w.dir, "init", "--bare", "--initial-branch=main", "--template=", "remote.git")
	p := w.join("judge")
	defer parties.Delete(p.repo.Dir)
	for _, content := range []string{"initial\n", "edited\n"} {
		if err := os.WriteFile(filepath.Join(p.repo.Dir, "file"), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		if !stageFixture(p.repo, "") {
			t.Fatal("simulation clone fell back to git add")
		}
		if got := w.setUp(p.repo.Dir, "show", ":file"); got != strings.TrimSpace(content) {
			t.Fatal("unexpected staged contents", got)
		}
		w.setUp(p.repo.Dir, "commit", "-qm", "change")
	}
}
