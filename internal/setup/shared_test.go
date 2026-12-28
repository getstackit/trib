package setup

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraftForSharedWorkers(t *testing.T) {
	share := func(t *testing.T, files map[string]string, checks ...Check) (dir, said string) {
		dir = t.TempDir()
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var out strings.Builder
		source := func(_ fs.FS, d *Draft) error {
			for _, c := range checks {
				d.Add(c)
			}
			return nil
		}
		if err := Init(dir, &out, Shared, source); err != nil {
			t.Fatal(err)
		}
		return dir, out.String()
	}
	text := func(dir, name string) string {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		return string(data)
	}

	t.Run("without mise", func(t *testing.T) {
		dir, said := share(t, map[string]string{"go.mod": "module x\n\ngo 1.27.5\n", ".nvmrc": "v26.1\n"},
			Check{Name: "lint", Run: "golangci-lint run"},
			Check{Name: "test", Run: "set -e\ncd web && pnpm test\nCGO_ENABLED=0 go test ./...", Postgres: &Database{User: "me", Name: "my test", Version: "17"}})
		wantChecks(t, parsed(t, dir), map[string]string{
			"lint": "set -e\n. scripts/tools.sh\nexport GOMEMLIMIT=1GiB GOGC=50 # without these it can take 2 GB\ngolangci-lint run",
			"test": "set -e\n. scripts/tools.sh\nexport POSTGRES_USER=me POSTGRES_DB='my test'\n. scripts/postgres.sh\ncd web && pnpm test\nCGO_ENABLED=0 go test ./...",
		})
		if _, tools, _ := strings.Cut(text(dir, "mise.toml"), "[tools]\n"); tools != "go = \"1.27.5\"\ngolangci-lint = \"latest\"\nnode = \"26.1\"\npnpm = \"latest\"\n\"conda:postgresql\" = \"17\"\n" {
			t.Error(tools)
		}
		for _, name := range []string{toolsFile, postgresFile} {
			if out, err := exec.Command("sh", "-n", filepath.Join(dir, name)).CombinedOutput(); err != nil {
				t.Errorf("%s: %s", name, out)
			}
		}
		if !strings.Contains(said, "git add mise.toml scripts/postgres.sh scripts/tools.sh trib.yaml") || !strings.Contains(said, "      golangci-lint run\n") {
			t.Error(said)
		}
	})

	t.Run("with mise", func(t *testing.T) {
		mine := "[tools]\n\"aqua:golangci/golangci-lint\" = '2.16.0'\n\"go:gotest.tools/gotestsum\" = '1.13.0'\n[tasks.check]\n"
		dir, said := share(t, map[string]string{"mise.toml": mine}, Check{Name: "test", Run: "gotestsum && npm test"},
			Check{Name: "check", Run: "mise run --force check", Mise: []string{"check"}})
		if c := parsed(t, dir).Checks; strings.Contains(c["check"].Run, toolsFile) || text(dir, "mise.toml") != mine {
			t.Error(c, text(dir, "mise.toml"))
		}
		if !strings.Contains(said, "to mise.toml:\n       node = \"latest\"\n") || !strings.Contains(said, "GOMEMLIMIT=1GiB and GOGC=50 for the task") {
			t.Error(said)
		}
	})
}
