package engine

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestPartsOfARepository(t *testing.T) {
	// Each word is a file, and folder*9 stands for nine in there.
	for name, c := range map[string]struct{ files, want string }{
		"go":                 {"go.mod internal/engine*9 internal/server*7 internal/x.go doc*2", ". doc internal internal/engine internal/server"},
		"rust workspace":     {"Cargo.toml crates/cli/Cargo.toml crates/cli/src*9 crates/store/Cargo.toml crates/store/src*9", ". crates/cli crates/store"},
		"rust crate":         {"Cargo.toml src/main.rs src/engine*9 src/http*7 tests*3", ". src src/engine src/http tests"},
		"c# at the top":      {"App.sln Orders.Api/Orders.Api.csproj Orders.Api/Models*5 Orders.Api/Views*5 Shared/Shared.csproj Shared/Text*9", ". Orders.Api Shared"},
		"c# in src":          {"App.sln src/Orders/Orders.csproj src/Orders/Models*5 src/Shared/Shared.csproj src/Shared/Text*5", ". src/Orders src/Shared"},
		"python":             {"pyproject.toml src/shop/app.py src/shop/orders*9 src/shop/users*8 tests*5", ". src/shop src/shop/orders src/shop/users tests"},
		"java":               {"pom.xml src/main/java/com/acme/orders*9 src/main/java/com/acme/users*8 src/test/java/com/acme*4", ". src/main/java/com/acme/orders src/main/java/com/acme/users src/test"},
		"several languages":  {"apps/web/package.json apps/web/src/pages*9 services/api/pyproject.toml services/api/api*9 libs/schema*3", "apps/web libs services/api"},
		"no project":         {"Makefile lib/a*2 lib/b*2 lib/c*1 bin*5", ". bin lib"},
		"nothing but a file": {"README", "."},
	} {
		var files []string
		for f := range strings.FieldsSeq(c.files) {
			folder, many, ok := strings.Cut(f, "*")
			if !ok {
				files = append(files, f)
				continue
			}
			for i := range int(many[0] - '0') {
				files = append(files, fmt.Sprintf("%s/%d", folder, i))
			}
		}
		l, parts := newLayout(files), map[string]bool{}
		for _, f := range files {
			parts[l.folder(f)] = true
		}
		if got := strings.Join(slices.Sorted(maps.Keys(parts)), " "); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestPartsThatWorkAdds(t *testing.T) {
	a, _ := twoMachines(t)
	a.work("web", "web/page", "")
	head := a.git("rev-parse", "HEAD")
	l, err := a.repo.layout(head, []string{"services/new/Cargo.toml"})
	if err != nil {
		t.Fatal(err)
	}
	if got := l.folder("services/new/src/main.rs"); got != "services/new" {
		t.Errorf("new project is in %s", got)
	}
	if l, err = a.repo.layout(head, nil); err != nil || l.folder("services/new/src/main.rs") != "services" {
		t.Errorf("one piece of work changed what another is in: %v %v", l, err)
	}
}

func TestLayoutListingMatchesGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r, tree := selectionTree(t, format)
		commit, err := r.run("commit-tree", tree, "-m", "base")
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range []string{"160000 " + commit + "\tmodule", "100644 " + strings.Repeat("1", len(tree)) + "\tline\nbreak"} {
			if _, err := r.commands().Input(t.Context(), entry+"\x00", "update-index", "-z", "--index-info"); err != nil {
				t.Fatal(err)
			}
		}
		tree, err = r.run("write-tree", "--missing-ok")
		if err != nil {
			t.Fatal(err)
		}
		args := []string{"ls-tree", "-rz", "--name-only", "--full-tree", tree}
		want, err := r.run(args...)
		if err != nil {
			t.Fatal(err)
		}
		before := gitRuns(r.Dir)
		got, err := r.git(args...)
		if err != nil || got != want || gitRuns(r.Dir) != before {
			t.Fatalf("%s: got %q, want %q (%v)", format, got, want, err)
		}
		// A replacement on a subtree changes the listing without
		// changing the root ID or the previously cached answer.
		subtree, err := r.run("rev-parse", tree+":src")
		if err != nil {
			t.Fatal(err)
		}
		empty, err := r.run("mktree")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.run("replace", subtree, empty); err != nil {
			t.Fatal(err)
		}
		replaced, err := r.run(args...)
		if err != nil || replaced == want {
			t.Fatal(replaced, err)
		}
		if got, err := r.git(args...); err != nil || got != replaced {
			t.Fatal(got, err)
		}
		deep := tree
		for range shortWalk {
			deep, err = r.commands().Input(t.Context(), "040000 tree "+deep+"\tchild\n", "mktree")
			if err != nil {
				t.Fatal(err)
			}
		}
		if out, ok := r.treeNames(deep); ok || out != "" {
			t.Fatalf("partial listing %q", out)
		}
	}
}

func BenchmarkLayoutListing(b *testing.B) {
	r, tree := selectionTree(b, "sha1")
	for _, storage := range []string{"loose", "packed"} {
		if storage == "packed" {
			id, err := r.run("commit-tree", tree, "-m", "work")
			if err != nil {
				b.Fatal(err)
			}
			if _, err := r.run("update-ref", "refs/heads/work", id); err != nil {
				b.Fatal(err)
			}
			if _, err := r.run("repack", "-ad"); err != nil {
				b.Fatal(err)
			}
		}
		for _, method := range []string{"git", "native"} {
			b.Run(storage+"/"+method, func(b *testing.B) {
				for b.Loop() {
					if method == "git" {
						if _, err := r.run("ls-tree", "-rz", "--name-only", "--full-tree", tree); err != nil {
							b.Fatal(err)
						}
					} else if _, ok := r.treeNames(tree); !ok {
						b.Fatal("unexpected fallback")
					}
				}
			})
		}
	}
}
