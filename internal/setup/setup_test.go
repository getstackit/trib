package setup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/skills"
)

// project writes files to a new folder and runs Init there.
func project(t *testing.T, files map[string]string) (dir, said string, err error) {
	t.Helper()
	dir = t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out strings.Builder
	err = Init(dir, &out)
	return dir, out.String(), err
}

func parsed(t *testing.T, dir string) *config.Config {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, config.File))
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse(data)
	if err != nil {
		t.Fatalf("%v in\n%s", err, data)
	}
	return c
}

func wantChecks(t *testing.T, c *config.Config, want map[string]string) {
	t.Helper()
	for name, run := range want {
		if got := c.Checks[name].Run; got != run {
			t.Errorf("check %s runs %q, not %q", name, got, run)
		}
	}
	if len(c.Checks) != len(want) || len(c.Stages) != 1 || len(c.Stages[0].Checks) != len(want) {
		t.Errorf("got %v in %v", c.Checks, c.Stages)
	}
}

func TestDraftsFromTools(t *testing.T) {
	for name, tt := range map[string]struct {
		files, want map[string]string
	}{
		"mise": {map[string]string{"mise.toml": "[tasks.check]\nrun = 'x'\n[tasks.\"test:all\"]\n[tasks.test]\n[tasks.dev]\n", "go.mod": ""},
			map[string]string{"check": `export MISE_TRUSTED_CONFIG_PATHS="$(pwd -P)" && mise run --force check`, "test-all": `export MISE_TRUSTED_CONFIG_PATHS="$(pwd -P)" && mise run --force test:all`}},
		"npm": {map[string]string{"package.json": `{"scripts": {"test": "x", "lint": "y", "dev": "z"}}`, "pnpm-lock.yaml": ""},
			map[string]string{"test": "pnpm install --frozen-lockfile && pnpm run test", "lint": "pnpm install --frozen-lockfile && pnpm run lint"}},
		"go and rust": {map[string]string{"go.mod": "", "Cargo.toml": "", "package.json": `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1"}}`},
			map[string]string{"vet": "go vet ./...", "test": "go test ./...", "clippy": "cargo clippy --all-targets -- -D warnings", "test-2": "cargo test"}},
		"make": {map[string]string{"Makefile": "test: build\n\tx\nlint:\n\ty\ncheck := no\n"},
			map[string]string{"test": "make test", "lint": "make lint"}},
		"uv": {map[string]string{"pyproject.toml": "[dependency-groups]\ndev = ['pytest', 'ruff']\n", "uv.lock": ""},
			map[string]string{"test": "uv run --locked pytest", "lint": "uv run --locked ruff check ."}},
		"python without a lockfile": {map[string]string{"pyproject.toml": "[tool.pytest.ini_options]\n[tool.ruff]\n"},
			map[string]string{"test": "python3 -m venv .venv && .venv/bin/pip install -q . pytest && .venv/bin/python -m pytest"}},
		"one solution":  {map[string]string{"App.slnx": "", "src/App/App.csproj": ""}, map[string]string{"test": "dotnet test"}},
		"two solutions": {map[string]string{"My App.sln": "", "Other.sln": ""}, map[string]string{"test": "dotnet test 'My App.sln'"}},
		"folders": {map[string]string{"apps/web/package.json": `{"scripts": {"test": "x"}}`, "apps/web/package-lock.json": "", "apps/web/plugin/go.mod": "",
			"services/Orders.Api/Orders.Api.csproj": "", "it's/Cargo.toml": "", "web/node_modules/x/go.mod": "", "a/b/c/d/e/go.mod": "", ".x/go.mod": ""},
			map[string]string{"apps-web-test": "cd apps/web && npm ci && npm run test", "services-orders-api-test": "cd services/Orders.Api && dotnet test",
				"it-s-clippy": `cd 'it'\''s' && cargo clippy --all-targets -- -D warnings`, "it-s-test": `cd 'it'\''s' && cargo test`}},
		"another language in a folder": {map[string]string{"go.mod": "", "tools/go.mod": "", "web/package.json": `{"scripts": {"lint": "x"}}`},
			map[string]string{"vet": "go vet ./...", "test": "go test ./...", "web-lint": "cd web && npm install && npm run lint"}},
		"workspace": {map[string]string{"package.json": `{"workspaces": ["packages/*"]}`, "yarn.lock": "", "packages/a/package.json": `{"scripts": {"test": "x"}}`},
			map[string]string{"packages-a-test": "cd packages/a && yarn install --immutable && yarn run test"}},
		"mise monorepo": {map[string]string{"mise.toml": "monorepo_root = true\n[monorepo]\nconfig_roots = ['apps/*', 'gone']\n", "apps/web/mise.toml": "[tasks.test]\n[tasks.dev]\n", "apps/api/.mise.toml": "[tasks.lint]\n"},
			map[string]string{"apps-web-test": `export MISE_TRUSTED_CONFIG_PATHS="$(pwd -P)" && mise run --force //apps/web:test`, "apps-api-lint": `export MISE_TRUSTED_CONFIG_PATHS="$(pwd -P)" && mise run --force //apps/api:lint`}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, _, err := project(t, tt.files)
			if err != nil {
				t.Fatal(err)
			}
			wantChecks(t, parsed(t, dir), tt.want)
		})
	}
}

func TestInitKeepsWhatIsThere(t *testing.T) {
	dir, said, err := project(t, map[string]string{config.File: "mine", skillFiles[0]: "mine too", "go.mod": ""})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{config.File: "mine", skillFiles[0]: "mine too", skillFiles[1]: skills.Trib} {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
			t.Errorf("%s = %q", name, got)
		}
	}
	if !strings.Contains(said, skillFiles[0]+" differs") || !strings.Contains(said, "git add "+skillFiles[1]+"\n") {
		t.Error(said)
	}
}

func TestInitSaysWhenThereIsNothingToGoBy(t *testing.T) {
	dir, _, err := project(t, nil)
	if !errors.Is(err, ErrNothing) {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestInitStaysInTheRepository(t *testing.T) {
	outside := t.TempDir()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), nil, 0o644)
	if err := os.Symlink(outside, filepath.Join(dir, ".claude")); err != nil {
		t.Fatal(err)
	}
	if err := Init(dir, new(strings.Builder)); err == nil {
		t.Error("wrote through a link that leads out of the repository")
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("wrote %v", left)
	}
}

func TestExplicitMiseTasks(t *testing.T) {
	dir := t.TempDir()
	var out strings.Builder
	if err := Init(dir, &out, Mise([]string{"check:go", "web:install,check:web", "check:vhs"})); err != nil {
		t.Fatal(err)
	}
	c := parsed(t, dir)
	if strings.Join(c.Stages[0].Checks, ",") != "check-go,check-web,check-vhs" ||
		strings.Join(c.Checks["check-web"].Mise, ",") != "web:install,check:web" ||
		strings.Contains(out.String(), "mise settings") {
		t.Fatalf("%+v\n%s", c, out.String())
	}
}

func TestPreviewMiseDependencies(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mise.toml")
	project := "[tasks.check]\ndepends=['lint','web:test']\n[tasks.lint]\nrun='lint'\n[tasks.'web:test']\nrun='test'\n"
	if err := os.WriteFile(path, []byte(project), 0o600); err != nil {
		t.Fatal(err)
	}
	var preview strings.Builder
	if err := (Options{DryRun: true}).DraftProject(dir, &preview, SplitMise("check")); err != nil {
		t.Fatal(err)
	}
	if names, _ := os.ReadDir(dir); len(names) != 1 {
		t.Fatal(names)
	}
	if err := Init(dir, new(strings.Builder), SplitMise("check")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "trib.yaml"))
	if err != nil || !strings.Contains(preview.String(), string(data)) || len(parsed(t, dir).Checks) != 2 {
		t.Fatal(err, preview.String())
	}
	if err := SplitMise("lint")(os.DirFS(dir), new(Draft)); err == nil {
		t.Fatal("split executable task")
	}
}

func TestInstallSkillProtectsLinks(t *testing.T) {
	home := t.TempDir()
	name := filepath.Join(home, ".codex/skills/trib/SKILL.md")
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("mine", name); err != nil {
		t.Fatal(err)
	}
	if err := InstallSkill(home, new(strings.Builder), []string{"codex"}, true); err == nil {
		t.Fatal("replaced a symlink")
	}
	if target, err := os.Readlink(name); err != nil || target != "mine" {
		t.Fatalf("link now points to %q, %v", target, err)
	}
}
