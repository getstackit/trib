package ci

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/setup"
)

func TestDraftsWhatGitHubRuns(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"go.mod": "module x\n", // GitHub's commands win over this
		".github/workflows/ci.yml": `
on: {pull_request: , push: {branches: [main]}}
jobs:
  all:
    services: {postgres: {image: postgres}}
    steps:
      - uses: actions/checkout@v7
      - uses: golangci/golangci-lint-action@v9
      - run: sudo apt-get install -y poppler
      - run: npm ci
        working-directory: web
      - run: mise run test:all
      - {name: Unit tests, run: npm test, working-directory: web, env: {MODE: it's on}}
      - run: make test-db DATABASE=postgres://localhost
      - run: test "${{ github.ref }}" = refs/heads/main
      - run: npm run lint
        continue-on-error: true
      - run: |
          ./server &
          ./test-pages
      - name: Build both
        run: |
          false
          make build
`,
		".github/workflows/release.yml": "on: {push: {tags: ['v*']}}\njobs: {a: {steps: [{run: make test-release}]}}\n",
	} {
		path := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out strings.Builder
	if err := setup.Init(dir, &out, Sources...); err != nil {
		t.Fatal(err)
	}
	said := out.String()
	data, err := os.ReadFile(filepath.Join(dir, config.File))
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"test-all": "set -e\n(\ncd web && npm ci\n)\n(\nmise run test:all\n)",
		"unit-tests": `set -e
(
cd web && npm ci
)
(
export MODE='it'\''s on'; cd web && npm test
)`,
		"build-both": "set -e\n(\ncd web && npm ci\n)\n(\nset -e\nfalse\nmake build\n)",
	}
	for name, run := range want {
		if got := c.Checks[name].Run; got != run {
			t.Errorf("check %s runs %q, not %q", name, got, run)
		}
	}
	if len(c.Checks) != len(want) {
		t.Errorf("got %v", c.Checks)
	}
	for _, want := range []string{"golangci-lint-action@v9\n      it's a GitHub action", "it seems to need postgres",
		"values that only GitHub has", "in the background", "mise settings add trusted_config_paths"} {
		if !strings.Contains(said, want) {
			t.Errorf("didn't say %q:\n%s", want, said)
		}
	}
	if strings.Contains(said, "release") {
		t.Errorf("a release isn't a check:\n%s", said)
	}
}

// What comes out of several steps has to fail if one of them does.
func TestStepsStopAtTheFirstFailure(t *testing.T) {
	run := func(command string) error {
		cmd := exec.Command("sh", "-c", command)
		cmd.Dir = t.TempDir()
		if err := os.Mkdir(filepath.Join(cmd.Dir, "a b"), 0o755); err != nil {
			t.Fatal(err)
		}
		return cmd.Run()
	}
	for _, bash := range []bool{false, true} {
		for _, dir := range []string{"", "a b"} {
			good, bad := wrap("true\ntrue", dir, "", bash), wrap("false\ntrue", dir, "", bash)
			if err := run(join([]string{good, "true", good})); err != nil {
				t.Errorf("bash %v in %q: %v", bash, dir, err)
			}
			for _, steps := range [][]string{{bad, good}, {good, bad}, {bad}, {"false", good}} {
				if command := join(steps); run(command) == nil {
					t.Errorf("bash %v in %q passes: %s", bash, dir, command)
				}
			}
		}
	}
	for _, bash := range []bool{false, true} {
		bad := wrap("test 1 = 2; echo done", "a b", "", bash)
		good := wrap("echo start; test 1 = 1", "", "", bash)
		for _, steps := range [][]string{{bad}, {bad, good}, {"false", good}, {"false", "false || true"}, {"exit 0", "false"}, {"true", bad}} {
			if command := join(steps); run(command) == nil {
				t.Errorf("failed step passed: %s", command)
			}
		}
	}
	if run(wrap("true\ntrue", "missing", "", false)) == nil {
		t.Error("passes in a folder that isn't there")
	}
}

// Shared workers have no database, so a check starts the one that its job has beside it.
func TestDraftsAThrowawayPostgres(t *testing.T) {
	for services, want := range map[string]string{
		`{db: {image: 'postgres:17-alpine', env: {POSTGRES_USER: me, POSTGRES_DB: shop}, ports: ['5433:5432']}}`: "set -e\n(\nexport URL='postgres://me@localhost:'\"$PGPORT\"'/shop'; make migrate # first\n)\n(\nexport URL='postgres://me@localhost:'\"$PGPORT\"'/shop'; make test-db\n)",
		`{db: {image: 'postgis/postgis:17-3.5', ports: ['5433:5432']}}`:                                          "",
		`{db: {image: postgres}, cache: {image: redis}}`:                                                         "",
	} {
		dir := t.TempDir()
		os.MkdirAll(filepath.Join(dir, ".github/workflows"), 0o755)
		text := "on: push\njobs:\n  all:\n    services: " + services + "\n    env: {URL: 'postgres://me@localhost:5433/shop'}\n" +
			"    steps: [{run: 'make migrate # first'}, {run: make test-db}]\n"
		if err := os.WriteFile(filepath.Join(dir, ".github/workflows/ci.yml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		d := setup.Draft{Shared: true}
		if err := gitHubActions(os.DirFS(dir), &d); err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if len(d.Checks) != 0 {
				t.Errorf("%s: %+v", services, d.Checks)
			}
			continue
		}
		if len(d.Checks) != 1 || d.Checks[0].Run != want || *d.Checks[0].Postgres != (setup.Database{User: "me", Name: "shop", Version: "17"}) {
			t.Errorf("%s: %+v", services, d.Checks)
		}
	}
}

func TestInheritedShell(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".github/workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	const workflow = `on: push
defaults: {run: {shell: bash}}
jobs:
  all:
    steps:
      - run: test 1 = 2 | cat
      - run: test 2 = 3 | cat
        shell: sh
`
	if err := os.WriteFile(filepath.Join(dir, ".github/workflows/ci.yml"), []byte(workflow), 0o644); err != nil {
		t.Fatal(err)
	}
	d := setup.Draft{}
	if err := gitHubActions(os.DirFS(dir), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Checks) != 2 {
		t.Fatal(d.Checks)
	}
	for i, c := range d.Checks {
		err := exec.Command("sh", "-c", c.Run).Run()
		if (err != nil) != (i == 0) {
			t.Errorf("%s: %v", c.Run, err)
		}
	}
}

func TestBuildAndBrowserChecksShareAJobCheckout(t *testing.T) {
	const workflow = `on: push
jobs:
  baseline:
    steps:
      - run: mise run setup:frontend-install
      - run: mise run frontend:build
      - run: mise run backend:test:db
      - run: bunx playwright install --with-deps chromium
      - run: bunx playwright install chromium
      - run: mise run frontend:test:property
      - run: mise run frontend:test:browser
      - run: mise run lint
  web:
    steps:
      - run: npm run build
        working-directory: web
      - run: npm run test:e2e
        working-directory: app
      - run: npx playwright test
        working-directory: web
  separate:
    steps:
      - run: mise run frontend:test:browser
`
	d := setup.Draft{}
	if err := gitHubActions(fstest.MapFS{".github/workflows/ci.yml": {Data: []byte(workflow)}}, &d); err != nil {
		t.Fatal(err)
	}
	install := "mise run setup:frontend-install"
	want := []string{
		join([]string{install, "mise run frontend:build", "bunx playwright install chromium", "mise run frontend:test:property", "mise run frontend:test:browser"}),
		join([]string{install, "mise run backend:test:db"}),
		join([]string{install, "bunx playwright install chromium", "mise run lint"}),
		join([]string{"cd web && npm run build", "cd web && npx playwright test"}),
		"cd app && npm run test:e2e",
		"mise run frontend:test:browser",
	}
	if len(d.Checks) != len(want) {
		t.Fatalf("drafted %+v", d.Checks)
	}
	for i, run := range want {
		if d.Checks[i].Run != run {
			t.Errorf("check %d runs %q, want %q", i, d.Checks[i].Run, run)
		}
	}
}
