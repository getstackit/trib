package setup

import (
	_ "embed"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Shared makes the draft for workers that several projects share, see share.
func Shared(_ fs.FS, d *Draft) error {
	d.Shared = true
	return nil
}

// Database is a Postgres that a check needs, which the project's CI starts beside it.
type Database struct{ User, Name, Version string }

// What a check runs first. A project gets copies, since it may need other settings.
const (
	toolsFile    = "scripts/tools.sh"
	postgresFile = "scripts/postgres.sh"
)

//go:embed tools.sh
var toolsScript string

//go:embed postgres.sh
var postgresScript string

// Tools of mise that hold a command, if they are called something else than that.
var toolOf = map[string]string{
	"go": "go", "gofmt": "go", "golangci-lint": "golangci-lint", "gotestsum": "gotestsum",
	"node": "node", "npm": "node", "npx": "node", "pnpm": "pnpm", "yarn": "yarn", "bun": "bun",
	"cargo": "rust", "uv": "uv", "uvx": "uv", "python": "python", "python3": "python", "poetry": "poetry",
	"dotnet": "dotnet", "just": "just", "task": "task", "make": "make",
}

// Those that mise knows only by a longer name.
var longName = map[string]string{
	"gotestsum": "go:gotest.tools/gotestsum", "make": "conda:make", "postgresql": "conda:postgresql",
}

var (
	toolCall   = regexp.MustCompile(`(?m)(?:^|[;&|(]|\bdo\b|\bthen\b|\bexec\b)\s*(?:\w+=\S* )*([a-z][\w-]*)\b`)
	goVersion  = regexp.MustCompile(`(?m)^go (\d+\.\d+(?:\.\d+)?)`)
	numberOnly = regexp.MustCompile(`^v?(\d+(?:\.\d+)*)$`)
)

// share changes the draft for workers that several projects share. Those have mise and git, but
// none of a project's tools, no database and little memory. It returns files to add besides
// trib.yaml, and says what it can't do itself.
func (d *Draft) share(files fs.FS) (add map[string]string, notes []string) {
	add = map[string]string{}
	need := map[string]string{} // the version of each tool, or nothing
	linter := false
	for i := range d.Checks {
		c := &d.Checks[i]
		if len(c.Mise) > 0 {
			continue // mise brings the tools for its tasks
		}
		for _, m := range toolCall.FindAllStringSubmatch(c.Run, -1) {
			if tool := toolOf[m[1]]; tool != "" {
				need[tool] = ""
				if tool == "pnpm" || tool == "yarn" {
					need["node"] = ""
				}
			}
		}
		add[toolsFile] = toolsScript
		start := "set -e\n. " + toolsFile + "\n"
		if strings.Contains(c.Run, "golangci-lint") {
			linter = true
			start += "export GOMEMLIMIT=1GiB GOGC=50 # without these it can take 2 GB\n"
		}
		if db := c.Postgres; db != nil {
			need["postgresql"] = db.Version
			add[postgresFile] = postgresScript
			start += fmt.Sprintf("export POSTGRES_USER=%s POSTGRES_DB=%s\n. %s\n", word(db.User), word(db.Name), postgresFile)
		}
		c.Run = start + strings.TrimPrefix(c.Run, "set -e\n")
	}

	if m := goVersion.FindStringSubmatch(read(files, "go.mod")); m != nil && has(need, "go") {
		need["go"] = m[1]
	}
	for _, name := range []string{".nvmrc", ".node-version"} {
		if m := numberOnly.FindStringSubmatch(strings.TrimSpace(read(files, name))); m != nil && has(need, "node") {
			need["node"] = m[1]
		}
	}
	there, tools := toolsOf(files)
	var lines []string
	for _, tool := range slices.Sorted(maps.Keys(need)) {
		if slices.Contains(tools, tool) {
			continue
		}
		name, version := longName[tool], need[tool]
		if name == "" {
			name = tool
		} else {
			name = fmt.Sprintf("%q", name)
		}
		if version == "" {
			version = "latest"
		}
		lines = append(lines, fmt.Sprintf("%s = %q", name, version))
	}
	switch {
	case len(lines) == 0:
	case there == "":
		add["mise.toml"] = "# The tools that the checks in trib.yaml need. mise installs them.\n[tools]\n" + strings.Join(lines, "\n") + "\n"
	default:
		notes = append(notes, "Add the tools that the workers don't have to "+there+":\n       "+strings.Join(lines, "\n       "))
	}
	if !linter && strings.Contains(read(files, "mise.toml")+read(files, ".mise.toml"), "golangci-lint") {
		notes = append(notes, "golangci-lint can take 2 GB. Set GOMEMLIMIT=1GiB and GOGC=50 for the task that runs it.")
	}
	return add, append(notes,
		"A first run starts with empty caches and beside other checks, so it can take several\n     times longer than here. Raise time limits that are inside a command.",
		"The workers have no Git identity. A test that commits has to bring a name and an email.",
		"The docs have the rest, from the forge to the first landing: Add a project to a running trib.")
}

func has(m map[string]string, key string) bool { _, ok := m[key]; return ok }

// toolsOf returns the file that says which tools a project uses, and their names without
// where mise gets them from.
func toolsOf(files fs.FS) (file string, tools []string) {
	for _, name := range append(slices.Clone(miseNames), ".tool-versions") {
		text := read(files, name)
		if text == "" {
			continue
		}
		if file == "" {
			file = name
		}
		var names []string
		if name == ".tool-versions" {
			for line := range strings.Lines(text) {
				if words := strings.Fields(line); len(words) > 0 {
					names = append(names, words[0])
				}
			}
		} else {
			var c struct{ Tools map[string]any }
			toml.Decode(text, &c) // mise itself says what is wrong with it
			names = slices.Collect(maps.Keys(c.Tools))
		}
		for _, tool := range names {
			tool, _, _ = strings.Cut(tool, "[")
			tool = path.Base(tool[strings.LastIndexByte(tool, ':')+1:])
			switch tool {
			case "golang":
				tool = "go"
			case "nodejs":
				tool = "node"
			}
			tools = append(tools, tool)
		}
	}
	return file, tools
}
