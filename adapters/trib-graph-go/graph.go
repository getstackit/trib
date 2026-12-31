// Command trib-graph-go reports dependencies of Go checks from a Git tree.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/git"
)

// Read imports from Git, never the worktree. In particular don't run a build
// tool, download a module or evaluate a task from a proposed change.
type goGraph struct {
	roots    map[string][]string
	packages map[string][]goSource
}

type goSource struct {
	file    string
	imports []string
	embeds  bool
}

const goRootsFile = "trib.go.json"

func goPath(file string) bool {
	return strings.HasSuffix(file, ".go") && visibleToGo(file)
}

func visibleToGo(file string) bool {
	for part := range strings.SplitSeq(file, "/") {
		if part == "vendor" || part == "testdata" || strings.HasPrefix(part, "_") || strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

func main() { adapter.Graph(analyze) }

func analyze(ctx context.Context, q adapter.GraphRequest) (adapter.GraphAnswer, error) {
	if !git.IsID(q.Tree) {
		return adapter.GraphAnswer{}, fmt.Errorf("need a Git tree ID")
	}
	var planned []string
	if q.Planned {
		planned = q.Files
	}
	g, err := read(ctx, git.Repository{}, q.Tree, planned)
	if err != nil {
		return adapter.GraphAnswer{}, err
	}
	answer := adapter.GraphAnswer{Checks: []adapter.GraphInputs{}}
	for _, c := range q.Checks {
		targets := g.targets(c.Name, c.Run)
		if len(targets) == 0 {
			continue
		}
		item := adapter.GraphInputs{Name: c.Name, Packages: targets}
		in, err := g.inputs(targets)
		if err != nil {
			item.Problem = err.Error()
		} else {
			item.Files = slices.Sorted(maps.Keys(in.files))
			item.SourcePatterns = in.patterns
			item.CoversChanges = in.covers(q.Files)
		}
		answer.Checks = append(answer.Checks, item)
	}
	if len(answer.Checks) == 0 {
		return answer, fmt.Errorf("no simple go test commands or package lists in trib.go.json for this stage")
	}
	return answer, nil
}

// A go:embed directive could read any source under its directory.
func (in *goInputs) covers(changed []string) bool {
	for _, file := range changed {
		if !goPath(file) {
			return false
		}
		for _, dir := range in.embeds {
			if dir == "." || strings.HasPrefix(file, dir+"/") {
				return false
			}
		}
	}
	return true
}

func read(ctx context.Context, r git.Repository, tree string, planned []string) (*goGraph, error) {
	out, err := r.Run(ctx, "ls-tree", "-rlz", tree)
	if err != nil {
		return nil, err
	}
	var names, ids []string
	var total int64
	for entry := range strings.SplitSeq(out, "\x00") {
		header, file, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		if file == "go.work" || strings.HasSuffix(file, "/go.mod") && visibleToGo(file) {
			return nil, fmt.Errorf("expected a single Go module, found %q", file)
		}
		if file != "go.mod" && file != goRootsFile && !goPath(file) {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) != 4 || !strings.HasPrefix(fields[0], "100") {
			return nil, fmt.Errorf("expected a regular file at %q", file)
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil || size < 0 || size > 64<<20-total || len(ids) >= 50000 {
			return nil, fmt.Errorf("too many Go sources for a preview (limit 64 MiB or 50000 files)")
		}
		total += size
		names, ids = append(names, file), append(ids, fields[2])
	}
	data, err := r.Blobs(ctx, ids)
	if err != nil {
		return nil, err
	}
	files := make(map[string]string, len(names))
	for i, name := range names {
		files[name] = data[i]
	}
	// A proposed new source can add a package to ./... even before it
	// has contents. Existing paths keep their real imports.
	for _, name := range planned {
		if _, exists := files[name]; !exists && goPath(name) {
			files[name] = "package planned"
		}
	}
	return parseGoGraph(files)
}

func parseGoGraph(files map[string]string) (*goGraph, error) {
	g := &goGraph{packages: map[string][]goSource{}}
	if data, ok := files[goRootsFile]; ok {
		if err := json.Unmarshal([]byte(data), &g.roots); err != nil || g.roots == nil {
			return nil, fmt.Errorf("expected a map of checks to package lists in %s", goRootsFile)
		}
		for name, targets := range g.roots {
			if targets == nil {
				return nil, fmt.Errorf("expected a package list for %q in %s", name, goRootsFile)
			}
		}
	}
	mod, err := modfile.Parse("go.mod", []byte(files["go.mod"]), nil)
	if err != nil || mod.Module == nil {
		return nil, fmt.Errorf("need a valid go.mod at the repository root")
	}
	for _, rep := range mod.Replace {
		if rep.New.Version == "" {
			return nil, fmt.Errorf("cannot follow local replacements in go.mod")
		}
	}
	module := mod.Module.Mod.Path
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if !goPath(file) {
			continue
		}
		data := files[file]
		f, err := parser.ParseFile(token.NewFileSet(), file, data, parser.ImportsOnly)
		if err != nil {
			return nil, fmt.Errorf("cannot read imports in %q", file)
		}
		s := goSource{file: file}
		for line := range strings.Lines(data) {
			if strings.HasPrefix(strings.TrimSpace(line), "//go:embed") {
				s.embeds = true
				break
			}
		}
		for _, imp := range f.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return nil, fmt.Errorf("invalid import in %q", file)
			}
			if name == module {
				s.imports = append(s.imports, ".")
			} else if dir, local := strings.CutPrefix(name, module+"/"); local {
				s.imports = append(s.imports, dir)
			}
		}
		dir := path.Dir(file)
		g.packages[dir] = append(g.packages[dir], s)
	}
	return g, nil
}

// Infer only literal package arguments. A script, shell expansion or a
// flag taking its own argument needs an explicit list.
func (g *goGraph) targets(name, command string) []string {
	if roots, ok := g.roots[name]; ok {
		return roots
	}
	command = strings.TrimSpace(command)
	args := strings.Fields(command)
	if len(args) < 2 || args[0] != "go" || args[1] != "test" || strings.ContainsAny(command, "\r\n;&|$<>*`'\"()\\") {
		return nil
	}
	if len(args) == 2 {
		return []string{"."}
	}
	for _, arg := range args[2:] {
		if arg != "." && !strings.HasPrefix(arg, "./") {
			return nil
		}
	}
	return args[2:]
}

type goInputs struct {
	files    map[string]bool
	patterns []string
	embeds   []string
}

func (g *goGraph) inputs(patterns []string) (*goInputs, error) {
	roots := map[string]bool{}
	for _, pattern := range patterns {
		p, exclude := strings.CutPrefix(pattern, "!")
		base, recursive := strings.CutSuffix(p, "/...")
		if base != "." && (!strings.HasPrefix(base, "./") || "./"+path.Clean(base) != base || strings.Contains(base, "...")) {
			return nil, fmt.Errorf("unsupported package pattern %q", pattern)
		}
		base = path.Clean(base)
		matched := false
		for dir := range g.packages {
			if dir == base || recursive && (base == "." || strings.HasPrefix(dir, base+"/")) {
				matched = true
				if _, known := roots[dir]; exclude || !known {
					roots[dir] = !exclude
				}
			}
		}
		if !matched && !exclude {
			return nil, fmt.Errorf("no Go package matches %q", pattern)
		}
	}
	var todo []string
	for _, dir := range slices.Sorted(maps.Keys(roots)) {
		if roots[dir] {
			todo = append(todo, dir)
		}
	}
	if len(todo) == 0 {
		return nil, fmt.Errorf("no Go packages selected")
	}
	in := &goInputs{files: map[string]bool{}}
	seen := map[string]bool{}
	for len(todo) > 0 {
		dir := todo[0]
		todo = todo[1:]
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if len(g.packages[dir]) == 0 {
			return nil, fmt.Errorf("cannot resolve local import in %q", dir)
		}
		in.patterns = append(in.patterns, path.Join(dir, "*.go"))
		// Test imports count only for packages under test, never just
		// because another package imports their production code.
		if !roots[dir] {
			in.patterns = append(in.patterns, "!"+path.Join(dir, "*_test.go"))
		}
		for _, src := range g.packages[dir] {
			if !roots[dir] && strings.HasSuffix(src.file, "_test.go") {
				continue
			}
			in.files[src.file] = true
			todo = append(todo, src.imports...)
			if src.embeds {
				in.embeds = append(in.embeds, dir)
			}
		}
	}
	slices.Sort(in.patterns)
	return in, nil
}
