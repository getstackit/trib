package engine

import (
	"encoding/hex"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/getstackit/trib/internal/git"
)

// layout tells which part of a repository a file is in, whatever language that is written in.
//
// A part is the nearest folder with a project file, such as Cargo.toml or a .csproj. Files
// outside of any project go by the folder at the top that they are in. A folder with more than
// half of all files says little, so those in it go by the folder below that, and so on.
type layout struct {
	projects map[string]bool // folders with a project file
	files    map[string]int  // how many are in a folder and below, without those of projects in it
	all      int
}

// projectFiles are how build tools mark where a project begins.
var projectFiles = []string{"go.mod", "Cargo.toml", "package.json", "pyproject.toml", "setup.py",
	"pom.xml", "build.gradle", "build.gradle.kts", "Gemfile", "composer.json", "mix.exs", "Package.swift"}

// dotnetProjects have a name of their own.
var dotnetProjects = []string{".csproj", ".fsproj", ".vbproj"}

func isProjectFile(file string) bool {
	return slices.Contains(projectFiles, path.Base(file)) || slices.Contains(dotnetProjects, path.Ext(file))
}

// folderIn returns the folder of a file, or nothing if it is at the top.
func folderIn(file string) string {
	folder, _ := path.Split(file)
	return strings.TrimSuffix(folder, "/")
}

func newLayout(files []string) *layout {
	l := &layout{projects: map[string]bool{}, files: map[string]int{}, all: len(files)}
	for _, file := range files {
		if isProjectFile(file) {
			l.projects[folderIn(file)] = true
		}
	}
	for _, file := range files {
		folder, project := folderIn(file), l.project(file)
		for l.files[folder]++; folder != project; l.files[folder]++ {
			folder = folderIn(folder)
		}
	}
	return l
}

// project returns the folder of the project that a file is in, or nothing if that is the top.
func (l *layout) project(file string) string {
	folder := folderIn(file)
	for folder != "" && !l.projects[folder] {
		folder = folderIn(folder)
	}
	return folder
}

// folder returns the part that a file is in, or "." for files at the top.
func (l *layout) folder(file string) string {
	part := l.project(file)
	for part == "" || l.files[part]*2 > l.all {
		rest := strings.TrimPrefix(file[len(part):], "/")
		next, _, below := strings.Cut(rest, "/")
		if !below {
			break
		}
		part = path.Join(part, next)
	}
	if part == "" {
		return "."
	}
	return part
}

func layoutListing(args []string) bool {
	return len(args) == 4 && args[0] == "-rz" && args[1] == "--name-only" && args[2] == "--full-tree" && isID(args[3])
}

// Match recursive ls-tree order without opening any blobs. Bound the
// speculative walk, including repeated subtrees, and never return a
// partial listing. The caller has checked for replacement objects.
func (r Repo) treeNames(tree string) (string, bool) {
	var out strings.Builder
	ok := r.walkSmallTree(tree, func(mode, name string, _ []byte) bool {
		if out.Len() > 256<<10 {
			return false
		}
		if mode != "40000" {
			out.WriteString(name)
			out.WriteByte(0)
		}
		return true
	})
	if !ok {
		return "", false
	}
	return out.String(), true
}

func (r Repo) walkSmallTree(tree string, visit func(mode, path string, id []byte) bool) bool {
	dirs, ok := r.gitDirs()
	if !ok {
		return false
	}
	reader := git.ObjectReader{Dirs: dirs}
	defer reader.Close()
	remaining := shortWalk
	var walk func(string, string) bool
	walk = func(id, prefix string) bool {
		if remaining == 0 {
			return false
		}
		remaining--
		kind, data, ok := reader.Read(id)
		if !ok || kind != "tree" || len(data) > 128<<10 {
			return false
		}
		for len(data) > 0 {
			mode, name, raw, next, ok := git.NextTreeEntry(data, len(id))
			if !ok || !visit(mode, prefix+name, raw) {
				return false
			}
			switch mode {
			case "40000":
				if !walk(hex.EncodeToString(raw), prefix+name+"/") {
					return false
				}
			case "100644", "100755", "120000", "160000":
			default:
				return false
			}
			data = next
		}
		return true
	}
	return walk(tree, "")
}

// lastLayout remembers the layout of the newest commit that was asked about. Every status asks,
// and listing the files of a big repository takes a while.
var lastLayout struct {
	sync.Mutex
	tree string
	*layout
}

// layout returns the one of a commit. Projects that only the touched files begin count too.
func (r Repo) layout(commit string, touched []string) (*layout, error) {
	tree, err := r.tree(commit)
	if err != nil {
		return nil, err
	}
	lastLayout.Lock()
	l, known := lastLayout.layout, lastLayout.tree == tree
	lastLayout.Unlock()
	if !known {
		out, err := r.git("ls-tree", "-rz", "--name-only", "--full-tree", tree)
		if err != nil {
			return nil, err
		}
		l = newLayout(strings.FieldsFunc(out, func(c rune) bool { return c == 0 }))
		lastLayout.Lock()
		lastLayout.tree, lastLayout.layout = tree, l
		lastLayout.Unlock()
	}
	own := *l
	own.projects = maps.Clone(l.projects)
	for _, file := range touched {
		if isProjectFile(file) {
			own.projects[folderIn(file)] = true
		}
	}
	return &own, nil
}
