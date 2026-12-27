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
