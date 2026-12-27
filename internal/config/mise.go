package config

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Keep the command self-contained. It travels to workers, appears in reproduction
// instructions and identifies the evidence, including the order of setup tasks.
const misePrefix = `export MISE_TRUSTED_CONFIG_PATHS="$(pwd -P)" && mise run --force `

func RunsMise(command string) bool {
	return strings.HasPrefix(command, misePrefix) || strings.Contains(command, "'\n"+misePrefix) // after its parameters
}

// Only accept literal task names, never options, patterns or shell syntax. In a monorepo they
// can start with the project that has the task: //apps/web:test, or //:test for the top.
// https://mise.jdx.dev/tasks/monorepo.html
var taskName = regexp.MustCompile(`^(//((` + projectFolder + `/)*` + projectFolder + `)?:)?[a-zA-Z0-9_][a-zA-Z0-9_.-]*(:[a-zA-Z0-9_][a-zA-Z0-9_.-]*)*$`)

// projectFolder leaves out names that only have dots, which are patterns or lead elsewhere.
const projectFolder = `\.*[a-zA-Z0-9_@+-][a-zA-Z0-9_@+.-]*`

// taskProject returns the folder of the project that a task is in, or nothing for the top,
// and whether the task's name says so.
func taskProject(task string) (folder string, named bool) {
	rest, named := strings.CutPrefix(task, "//")
	folder, _, _ = strings.Cut(rest, ":")
	return folder, named
}

func decodeMise(node *yaml.Node) ([]string, string, error) {
	values := []*yaml.Node{node}
	if node.Kind == yaml.SequenceNode {
		values = node.Content
	}
	if len(values) == 0 {
		return nil, "", fmt.Errorf("line %d: mise needs at least one task", node.Line)
	}
	var tasks []string
	for _, value := range values {
		task := resolve(value)
		if task.ShortTag() != "!!str" || !taskName.MatchString(task.Value) {
			return nil, "", fmt.Errorf("line %d: invalid mise task %q, expected a name such as check:web or //apps/web:test", value.Line, task.Value)
		}
		tasks = append(tasks, task.Value)
	}
	return tasks, misePrefix + strings.Join(tasks, " && mise run --force "), nil
}

// miseFiles are the files that decide which tools and tasks mise runs, in any folder,
// since a task can work in one that has its own. Most projects have only a few of them.
// https://mise.jdx.dev/configuration.html#mise-toml and
// https://mise.jdx.dev/tasks/task-configuration.html
var miseFiles = []string{
	"**/mise.toml", "**/mise.*.toml", "**/.mise.toml", "**/.mise.*.toml",
	"**/miserc.toml", "**/.miserc.toml", "**/.miserc.*.toml",
	"**/mise.lock", "**/mise.*.lock",
	"**/.mise/**", "**/.config/mise/**",
	"**/mise/config.toml", "**/mise/config.*.toml", "**/mise/conf.d/**", "**/mise/locks/**", "**/mise/tasks/**",
	"**/mise-tasks/**", "**/.mise-tasks/**",
	// Version files of other tools, which mise reads if a project turns that on. Files
	// that are mostly about something else, such as go.mod, have to be listed.
	"**/.tool-versions", "**/.*-version", "**/.python-versions", "**/.nvmrc", "**/.yvmrc", "**/.sdkmanrc",
	"**/.chezmoiversion", "**/rust-toolchain.toml", "**/rust-toolchain", "**/global.json",
}

// Always has patterns for the files that the check gets if they are there, whatever Files
// says. Without them, a check could go on passing on evidence from another version of a tool.
//
// If the names of all its tasks say which project they are in, those are only the ones of
// these projects and of the folders above them, so a change to another project's tools
// doesn't rerun it. mise refuses to run a task that depends on one it can't find.
func (c Check) Always() []string {
	if len(c.Mise) == 0 {
		return nil
	}
	var own []string
	for _, task := range c.Mise {
		project, named := taskProject(task)
		if !named {
			return miseFiles
		}
		for _, folder := range foldersTo(project) {
			for _, file := range miseFiles {
				if folder != "" && folder == project {
					own = append(own, folder+"/"+file)
				} else {
					own = append(own, path.Join(folder, strings.TrimPrefix(file, "**/")))
				}
			}
		}
	}
	slices.Sort(own)
	return slices.Compact(own)
}

// foldersTo lists a folder and those above it, from the top.
func foldersTo(folder string) []string {
	folders := []string{""}
	for i := range folder {
		if folder[i] == '/' {
			folders = append(folders, folder[:i])
		}
	}
	if folder != "" {
		folders = append(folders, folder)
	}
	return folders
}

// MiseFolders are those whose mise configuration names tools for the project's checks: the top,
// and each project that a task is in, with the folders above it.
func (c *Config) MiseFolders() []string {
	folders := []string{""}
	for _, check := range c.Checks {
		for _, task := range check.Mise {
			project, _ := taskProject(task)
			if strings.HasPrefix(task, "//") {
				folders = append(folders, foldersTo(project)...)
			}
		}
	}
	slices.Sort(folders)
	return slices.Compact(folders)
}
