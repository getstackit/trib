package engine

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Only fixture helpers take this shortcut. Tests comparing against the
// Git executable use Repo.run, and application commands are unaffected.
func (r Repo) fixtureGit(args ...string) (string, error) {
	if len(args) == 2 && args[0] == "rev-parse" {
		if id, ok := r.fixtureRevision(args[1]); ok {
			return id, nil
		}
	}
	return r.git(args...)
}

var fixtureName = regexp.MustCompile("^[a-z][a-zA-Z0-9_/-]*$")

func (r Repo) fixtureRevision(rev string) (string, bool) {
	name, tree := strings.CutSuffix(rev, "^{tree}")
	if name != "HEAD" {
		// Leave pseudorefs, paths, revision operators and options to Git.
		if !fixtureName.MatchString(name) || isID(name) {
			return "", false
		}
		if _, err := os.Lstat(filepath.Join(r.Dir, name)); !os.IsNotExist(err) {
			return "", false
		}
	}
	_, id := r.resolve(name)
	if !isID(id) {
		return "", false
	}
	if !tree {
		return id, true
	}
	if !r.plainHistory() {
		return "", false
	}
	root, _, ok := r.looseLinks(id)
	if !ok {
		return "", false
	}
	kind, _, ok := r.object(root)
	return root, ok && kind == "tree"
}

func TestFixtureRevisionMatchesGit(t *testing.T) {
	a, _ := twoMachines(t)
	check := func(revs ...string) {
		t.Helper()
		for _, rev := range revs {
			want, err := a.repo.run("rev-parse", rev)
			if err != nil {
				t.Fatal(err)
			}
			before := gitRuns(a.repo.Dir)
			if got := a.git("rev-parse", rev); got != want || gitRuns(a.repo.Dir) != before {
				t.Fatalf("%s: got %q, want %q without running Git", rev, got, want)
			}
		}
	}
	check("HEAD", "main", "origin/main", "HEAD^{tree}")
	a.git("switch", "-qc", "topic")
	a.more("new")
	check("HEAD", "topic", "HEAD^{tree}", "main")
	a.git("tag", "topic", "main")
	a.git("pack-refs", "--all")
	check("HEAD", "topic", "refs/heads/topic", "origin/main")
	a.git("switch", "-q", "--detach", "main")
	check("HEAD", "HEAD^{tree}")
	a.write("main", "path conflict")
	for _, name := range []string{"main", "main~1", "HEAD:trib.yaml", "--verify", "missing", "new", "@{-1}"} {
		if _, ok := a.repo.fixtureRevision(name); ok {
			t.Fatalf("expected fallback for %q", name)
		}
	}
}

func BenchmarkFixtureRevision(b *testing.B) {
	r := Repo{Dir: b.TempDir()}
	if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
		b.Fatal(err)
	}
	if err := firstCheckout(b.Context(), r, []byte("settings\n")); err != nil {
		b.Fatal(err)
	}
	for _, rev := range []string{"HEAD", "main", "HEAD^{tree}"} {
		want, err := r.run("rev-parse", rev)
		if err != nil {
			b.Fatal(err)
		}
		for _, method := range []string{"git", "refs"} {
			b.Run(rev+"/"+method, func(b *testing.B) {
				for b.Loop() {
					if method == "git" {
						if got, err := r.run("rev-parse", rev); err != nil || got != want {
							b.Fatal(got, err)
						}
					} else if got, ok := r.fixtureRevision(rev); !ok || got != want {
						b.Fatal(got, ok)
					}
				}
			})
		}
	}
}
