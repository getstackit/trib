package engine

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/git"
)

// TestMain isolates system and user settings. Match only the exact config
// written by newFixture and shareFixture. Leave includes, URL rewrites,
// quoted paths and custom remotes to Git.
func (r Repo) fixtureQuery(args []string) (string, bool) {
	config := slices.Equal(args, []string{"config", "--get", "--default=", "remote.origin.url"})
	url := slices.Equal(args, []string{"remote", "get-url", "origin"})
	if !config && !url && (len(args) < 4 || !slices.Equal(args[:3], []string{"ls-remote", "--refs", "origin"})) {
		return "", false
	}
	if os.Getenv("GIT_CONFIG_PARAMETERS") != "" || os.Getenv("GIT_CONFIG_COUNT") != "" {
		return "", false
	}
	data, ok := r.shared("config")
	template, read := (Repo{Dir: filepath.Join(templates(), "work")}).shared("config")
	extra, prefix := strings.CutPrefix(data, template)
	if !ok || !read || !prefix {
		return "", false
	}
	if config && extra == "" {
		return "\n", true
	}
	dir := fixtureOrigin(extra)
	if dir == "" || strings.ContainsAny(dir, "#;\r\t") || strings.TrimSpace(dir) != dir {
		return "", false
	}
	tail, ok := strings.CutPrefix(extra, "[remote \"origin\"]\n\turl = "+dir+"\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n")
	if !ok || !trackingSections.MatchString(tail) {
		return "", false
	}
	if config || url {
		return dir + "\n", true
	}
	remote, ok := plainOrigin(r)
	if !ok || remote.Dir != dir || sessionFor(remote) == nil {
		return "", false
	}
	return fixtureRemoteRefs(remote, nil, args)
}

// The simulator owns a separate view that it invalidates at every
// push, including races and pushes whose acknowledgements are lost.
func fixtureRemoteRefs(remote Repo, view *simRefView, args []string) (string, bool) {
	if len(args) < 4 || !slices.Equal(args[:3], []string{"ls-remote", "--refs", "origin"}) {
		return "", false
	}
	for _, ref := range args[3:] {
		if !strings.HasPrefix(ref, "refs/") || strings.ContainsAny(ref, "*?[\\") {
			return "", false
		}
	}
	refs, ok := view.read(remote)
	if !ok || refs["HEAD"] == "" {
		return "", false
	}
	// ls-remote accepts suffix matches even with a full ref name.
	var out strings.Builder
	for _, ref := range slices.Sorted(maps.Keys(refs)) {
		if !strings.HasPrefix(ref, "refs/") {
			continue
		}
		for _, pattern := range args[3:] {
			if ref == pattern || strings.HasSuffix(ref, "/"+pattern) {
				if id := refs.ID(ref); id != "" {
					fmt.Fprintf(&out, "%s\t%s\n", id, ref)
				}
				break
			}
		}
	}
	return out.String(), true
}

func TestFixtureOriginQueries(t *testing.T) {
	a, b := twoMachines(t)
	remote, ok := plainOrigin(a.repo)
	if !ok {
		t.Fatal("no origin")
	}
	compare := func(args ...string) {
		t.Helper()
		got, ok := b.repo.fixtureQuery(args)
		want, err := (git.Repository{Dir: b.repo.Dir}).Run(t.Context(), args...)
		if !ok || err != nil || strings.TrimSpace(got) != want {
			t.Fatalf("%q: %q (%t) want %q (%v)", args, got, ok, want, err)
		}
	}
	compare("remote", "get-url", "origin")
	compare("config", "--get", "--default=", "remote.origin.url")
	const name = "refs/heads/main"
	list := []string{"ls-remote", "--refs", "origin", name, name, "refs/heads/missing"}
	compare(list...)
	a.push("next")
	compare(list...)
	if _, err := remote.run("update-ref", "refs/heads/"+name, name); err != nil {
		t.Fatal(err)
	}
	compare(list...)
	if _, err := remote.run("config", "uploadpack.hideRefs", "refs/heads"); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.repo.fixtureQuery(list); ok {
		t.Fatal("ignored hideRefs")
	}
	b.git("remote", "set-url", "origin", "file://"+remote.Dir)
	if _, ok := b.repo.fixtureQuery([]string{"remote", "get-url", "origin"}); ok {
		t.Fatal("custom URL")
	}
}

func TestSimulationRemoteQueries(t *testing.T) {
	a, _, p := simulationClones(t)
	p.originView = new(simRefView)
	remote, ok := p.localOrigin()
	if !ok {
		t.Fatal("no local origin")
	}
	const ref = "refs/heads/main"
	check := func(want string) {
		t.Helper()
		got, err := (git.Repository{Dir: p.repo.Dir, Exec: p.run}).Run(t.Context(), "ls-remote", "--refs", "origin", ref)
		if err != nil || got != want+"\t"+ref || p.seen["git commands"] != 0 {
			t.Fatal(got, err, p.seen)
		}
	}
	check(a.git("rev-parse", "HEAD"))
	finish := p.originView.writing()
	a.push("changed")
	next := a.git("rev-parse", "HEAD")
	check(next)
	finish()
	check(next)
	if _, ok := fixtureRemoteRefs(remote, p.originView, []string{"ls-remote", "--refs", "origin", "refs/heads/*"}); ok {
		t.Fatal("accepted pattern")
	}
}
