package setup

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Mise drafts one check per -mise flag. Earlier tasks prepare the same
// checkout as the final task, which supplies the check name.
func Mise(groups []string) Source {
	return func(_ fs.FS, d *Draft) error {
		for _, group := range groups {
			d.addMise(strings.Split(group, ","), "trib init -mise")
		}
		return nil
	}
}

func (d *Draft) addMise(tasks []string, from string) {
	name := checkName(tasks[len(tasks)-1])
	d.Add(Check{Name: name, Run: "mise run --force " + strings.Join(tasks, " && mise run --force "), From: from, Mise: tasks})
}

// tools adds the usual checks of the tools that a project uses. What the top of it has goes
// first, and then come the folders with a project in a language that the top doesn't have.
func (d *Draft) tools(files fs.FS) error {
	for _, name := range miseNames {
		text := read(files, name)
		for _, task := range wanted(miseTasks(text)) {
			d.addMise([]string{task}, name)
		}
		if err := d.miseProjects(files, name, text); err != nil {
			return err
		}
	}
	if len(d.Checks) > 0 {
		return nil // those cover the rest
	}
	known := d.project(files, ".")
	if len(d.Checks) == 0 {
		var found []string
		for _, m := range makeTarget.FindAllStringSubmatch(read(files, "Makefile"), -1) {
			found = append(found, m[1])
		}
		for _, target := range wanted(found) {
			d.Add(Check{Name: checkName(target), Run: "make " + target, From: "Makefile"})
		}
		if len(d.Checks) > 0 {
			return nil // as for mise
		}
	}
	return fs.WalkDir(files, ".", func(folder string, entry fs.DirEntry, err error) error {
		if folder == "." {
			return err
		}
		if err != nil || !entry.IsDir() {
			return nil // what can't be read has nothing to draft from
		}
		if name := entry.Name(); strings.HasPrefix(name, ".") || slices.Contains(notProjects, name) || strings.Count(folder, "/") >= deepest {
			return fs.SkipDir
		}
		if found := d.project(files, folder, known...); len(found) > 0 {
			return fs.SkipDir // it is likely to cover what is below it
		}
		return nil
	})
}

// notProjects are folders with other people's code, with what a build leaves behind, or with
// projects that only tests use.
var notProjects = []string{"node_modules", "vendor", "third_party", "target", "bin", "obj", "dist", "build", "testdata", "fixtures"}

// deepest is how many folders down a project can be.
const deepest = 4

var miseNames = []string{"mise.toml", ".mise.toml"}

func read(files fs.FS, name string) string {
	data, _ := fs.ReadFile(files, name)
	return string(data)
}

// wanted picks the tasks that look like checks.
func wanted(found []string) (tasks []string) {
	for _, want := range []string{"check", "lint", "typecheck", "fmt:check", "format:check", "build", "test", "test:all"} {
		if slices.Contains(found, want) && (want != "test" || !slices.Contains(found, "test:all")) {
			tasks = append(tasks, want)
		}
	}
	return tasks
}

func miseTasks(text string) (names []string) {
	for _, m := range miseTask.FindAllStringSubmatch(text, -1) {
		names = append(names, m[1]+m[2])
	}
	return names
}

// miseProjects adds the tasks of the projects that a monorepo's own mise configuration lists.
func (d *Draft) miseProjects(files fs.FS, name, text string) error {
	var top struct {
		Root     bool `toml:"monorepo_root"`
		Monorepo struct {
			Roots []string `toml:"config_roots"`
		} `toml:"monorepo"`
	}
	if text == "" {
		return nil
	}
	if _, err := toml.Decode(text, &top); err != nil || !top.Root {
		return nil // mise itself says what is wrong with it
	}
	for _, pattern := range top.Monorepo.Roots {
		folders, err := fs.Glob(files, path.Clean(pattern))
		if err != nil {
			return fmt.Errorf("%s: config_roots %q: %w", name, pattern, err)
		}
		for _, folder := range folders {
			for _, own := range miseNames {
				own = path.Join(folder, own)
				for _, task := range wanted(miseTasks(read(files, own))) {
					d.addMise([]string{"//" + folder + ":" + task}, own)
				}
			}
		}
	}
	return nil
}

// project adds the usual checks of the languages that a folder has a project in, except the
// known ones, and returns the languages that it found some for.
func (d *Draft) project(files fs.FS, folder string, known ...string) (languages []string) {
	text := func(name string) string { return read(files, path.Join(folder, name)) }
	has := func(name string) bool {
		_, err := fs.Stat(files, path.Join(folder, name))
		return err == nil
	}
	// The projects of a workspace share the lockfile at its top.
	locked := func(name string) bool {
		_, err := fs.Stat(files, name)
		return err == nil || has(name)
	}
	var language string
	is := func(name string, there bool) bool {
		language = name
		return there && !slices.Contains(known, name)
	}
	add := func(name, run, from string) {
		if !slices.Contains(languages, language) {
			languages = append(languages, language)
		}
		if folder != "." {
			name, run = checkName(folder+"/"+name), "cd "+word(folder)+" && "+run
		}
		d.Add(Check{Name: name, Run: run, From: path.Join(folder, from)})
	}
	if is("JavaScript", has("package.json")) {
		var p struct{ Scripts map[string]string }
		json.Unmarshal([]byte(text("package.json")), &p)
		if strings.Contains(p.Scripts["test"], "no test specified") {
			delete(p.Scripts, "test") // what npm init writes
		}
		run := "npm ci && npm run "
		switch {
		case locked("pnpm-lock.yaml"):
			run = "pnpm install --frozen-lockfile && pnpm run "
		case locked("yarn.lock"):
			run = "yarn install --immutable && yarn run "
		case locked("bun.lock"), locked("bun.lockb"):
			run = "bun install --frozen-lockfile && bun run "
		case !locked("package-lock.json"):
			run = "npm install && npm run "
		}
		for _, script := range wanted(slices.Collect(maps.Keys(p.Scripts))) {
			add(checkName(script), run+script, "package.json")
		}
	}
	if is("Go", has("go.mod")) {
		add("vet", "go vet ./...", "go.mod")
		add("test", "go test ./...", "go.mod")
	}
	if is("Rust", has("Cargo.toml")) {
		add("clippy", "cargo clippy --all-targets -- -D warnings", "Cargo.toml")
		add("test", "cargo test", "Cargo.toml")
	}
	if is("Python", has("pyproject.toml")) {
		// Each of these runs a tool in the project's own environment.
		run, pinned := "python3 -m venv .venv && .venv/bin/pip install -q . pytest && .venv/bin/python -m ", true
		switch {
		case locked("uv.lock"):
			run = "uv run --locked "
		case locked("poetry.lock"):
			run = "poetry install && poetry run "
		default:
			pinned = false
		}
		// Without a lockfile, there is no telling which version of a linter the project means.
		if pinned && strings.Contains(text("pyproject.toml"), "ruff") {
			add("lint", run+"ruff check .", "pyproject.toml")
		}
		if strings.Contains(text("pyproject.toml"), "pytest") || has("pytest.ini") {
			add("test", run+"pytest", "pyproject.toml")
		}
	}
	if solutions, projects := named(files, folder, ".sln", ".slnx"), named(files, folder, ".csproj", ".fsproj", ".vbproj"); is(".NET", len(solutions)+len(projects) > 0) {
		// With more than one of either, dotnet asks which it should take.
		all := append(solutions, projects...)
		run := "dotnet test"
		if len(all) > 1 {
			run += " " + word(all[0])
		}
		add("test", run, all[0])
	}
	return languages
}

// named returns the files in a folder that end like that.
func named(files fs.FS, folder string, endings ...string) (names []string) {
	entries, _ := fs.ReadDir(files, folder)
	for _, e := range entries {
		if !e.IsDir() && slices.Contains(endings, path.Ext(e.Name())) {
			names = append(names, e.Name())
		}
	}
	return names
}

// word is a name as a word of a shell command.
func word(name string) string {
	if plainWord.MatchString(name) {
		return name
	}
	return quote(name)
}

// checkName makes the name of a check out of a task or a path.
func checkName(name string) string {
	name = strings.Trim(notInNames.ReplaceAllString(strings.ToLower(name), "-"), "-_")
	if name == "" {
		return "check"
	}
	return name
}

var (
	miseTask   = regexp.MustCompile(`(?m)^\s*\[tasks\.(?:"([^"]+)"|([\w-]+))\]`)
	plainWord  = regexp.MustCompile(`^[\w./+@]+[\w./+@-]*$`)
	notInNames = regexp.MustCompile(`[^a-z0-9_-]+`)
	makeTarget = regexp.MustCompile(`(?m)^([\w-]+):(?:[^=]|$)`)
)

// SplitMise accepts only an aggregate made entirely of literal dependencies.
// Each child runs with all its own dependencies in its own checkout.
func SplitMise(name string) Source {
	return func(files fs.FS, d *Draft) error {
		for _, path := range miseNames {
			data, err := fs.ReadFile(files, path)
			if err != nil {
				continue
			}
			var project struct{ Tasks map[string]any }
			if _, err := toml.Decode(string(data), &project); err != nil {
				return fmt.Errorf("reading %s: %w", path, err)
			}
			task, _ := project.Tasks[name].(map[string]any)
			if task == nil {
				continue
			}
			deps, _ := task["depends"].([]any)
			if len(deps) == 0 || len(task) != 1 {
				return fmt.Errorf("%s is not a depends-only task, keep it together with -mise %s", name, name)
			}
			for _, dep := range deps {
				s, ok := dep.(string)
				if !ok || s == name || project.Tasks[s] == nil || strings.ContainsAny(s, " *?[]{}") {
					return fmt.Errorf("cannot split %s safely, keep it together with -mise %s", name, name)
				}
				d.addMise([]string{s}, path+" task "+name)
			}
			return nil
		}
		return fmt.Errorf("no task %q in mise.toml or .mise.toml", name)
	}
}
