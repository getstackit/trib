package engine

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/getstackit/trib/internal/git"
)

// Starting git is most of what trib costs, and mostly to hear again what it already
// said. So trib remembers answers, along with what they were about.

// answers has what git said about one repository.
type answers struct {
	mu          sync.Mutex
	dirs        git.Directories
	known       map[string]answer // by arguments and what those refer to
	size        int
	plainPacked os.FileInfo // last packed-refs verified to have no replacements
}

type answer struct {
	out string
	err error
}

// final says whether an answer holds as long as what it is about stays the same. An
// error doesn't, because what is missing now may be there after the next fetch. But
// merge-base also has one that means no.
func (a answer) final(args []string) bool {
	return a.err == nil || args[0] == "merge-base" && exitCode(a.err) == 1
}

// repositories holds the answers for each repository, by directory.
var repositories sync.Map

// maxAnswers is how many bytes of answers are kept for a repository.
const maxAnswers = 16 << 20

func (r Repo) answers() *answers {
	if a, ok := repositories.Load(r.Dir); ok {
		return a.(*answers)
	}
	a, _ := repositories.LoadOrStore(r.Dir, &answers{known: map[string]answer{}})
	return a.(*answers)
}

func (a *answers) remember(key string, said answer) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.size += len(key) + len(said.out); a.size > maxAnswers {
		clear(a.known)
		a.size = len(key) + len(said.out)
	}
	a.known[key] = said
}

// ask runs a git command, unless it is known what it would say.
func (r Repo) ask(args []string) (string, error) {
	about, ok := r.about(args)
	if !ok {
		return r.run(args...)
	}
	a, key := r.answers(), about
	a.mu.Lock()
	said, ok := a.known[key]
	a.mu.Unlock()
	if ok {
		return said.out, said.err
	}
	if said.out, ok = r.read(args); !ok {
		said.out, said.err = r.run(args...)
	}
	if !said.final(args) {
		return said.out, said.err
	}
	// A ref may have moved before git got to it.
	// A snapshot may still have the old name after Git read a new one.
	// Only the live refs can validate an entry for the shared answer cache.
	if now, ok := (Repo{Dir: r.Dir}).about(args); ok && now == about {
		a.remember(key, said)
	}
	return said.out, said.err
}

// recall returns the answer to a git command if it is known.
func (r Repo) recall(args []string) (string, bool) {
	about, ok := r.about(args)
	if !ok {
		return "", false
	}
	a := r.answers()
	a.mu.Lock()
	defer a.mu.Unlock()
	said, ok := a.known[about]
	return said.out, ok && said.err == nil
}

// about returns all that the answer to a git command depends on, apart from objects,
// which never change. That is the command, with ids in place of names, and what else it
// reads. Commands that come down to the same are about the same. It reports false if it
// can't tell, and for commands that don't only read.
func (r Repo) about(args []string) (about string, ok bool) {
	if len(args) == 0 {
		return "", false
	}
	asked := strings.Join(args, "\x00") + "\x00\x00"
	command, args := args[0], args[1:]
	switch command {
	case "remote", "config":
		if command == "config" && !slices.Equal(args, []string{"--list", "--name-only"}) && (len(args) < 2 || args[0] != "--get" ||
			len(args) != 2 && (len(args) != 3 || args[1] != "--default=")) {
			return "", false
		}
		if command == "remote" && len(args) > 0 && args[0] != "get-url" {
			return "", false
		}
		config, ok := r.shared("config")
		return asked + config, ok
	case "for-each-ref":
		var under []string
		for _, arg := range args {
			if name, ok := strings.CutPrefix(arg, "--no-merged="); ok && !isID(name) {
				return "", false
			}
			if !strings.HasPrefix(arg, "-") {
				under = append(under, arg)
			}
		}
		if len(under) == 0 {
			return "", false
		}
		// Replacement objects can change commit fields without moving a ref.
		refs, ok := r.refList(append(under, "refs/replace/")...)
		if !ok {
			return "", false
		}
		shallow, ok := r.shared("shallow")
		return asked + refs + shallow, ok
	case "cat-file":
		if len(args) != 2 || args[0] != "blob" {
			return "", false
		}
		args = args[1:]
	case "rev-parse":
		if len(args) == 0 || args[0] != "--verify" {
			return "", false
		}
	case "diff-tree":
		// File comparisons between immutable trees recur across shards.
		if len(args) != 7 || !slices.Equal(args[:4], []string{"-r", "--no-renames", "--name-only", "-z"}) || !isID(args[4]) || !isID(args[5]) || args[6] != "--" {
			return "", false
		}
		return asked, true
	case "ls-tree":
		if layoutListing(args) {
			return asked, r.plainHistory()
		}
	case "log", "rev-list", "merge-base":
	default:
		return "", false
	}
	var said strings.Builder
	said.WriteString(command)
	found := false
	for i, arg := range args {
		if arg == "--" && (command == "log" || command == "rev-list") {
			said.WriteString("\x00" + strings.Join(args[i:], "\x00")) // only paths come after this
			break
		}
		if arg == "--stdin" || arg == "--" || arg == "--all" {
			return "", false
		}
		said.WriteByte(0)
		if strings.HasPrefix(arg, "-") {
			said.WriteString(arg)
			continue
		}
		for i, name := range strings.Split(arg, "..") {
			if i > 0 {
				said.WriteString("..")
			}
			if left, ok := strings.CutPrefix(name, "^"); ok {
				said.WriteByte('^')
				name = left
			}
			rest := ""
			if i := strings.IndexAny(name, ":^~"); i >= 0 {
				name, rest = name[:i], name[i:]
			}
			found = true
			if isID(name) {
				said.WriteString(name + rest)
				continue
			}
			_, id := r.resolve(name)
			if id == "" {
				return "", false
			}
			said.WriteString(id + rest)
		}
	}
	if !found {
		return "", false
	}
	if command == "rev-parse" || command == "cat-file" || command == "log" && localLogFormat(args) {
		// Replacements can change the tree or its contents without
		// moving the named commit. Leave these repositories to Git.
		if command == "log" && args[0] == "--first-parent" && (args[1] == cleanupFormat || len(args) == 6) {
			config, ok := r.shared("config")
			return said.String() + "\x00" + config, ok && r.plainHistory()
		}
		return said.String(), r.plainHistory()
	}
	// This says where a history ends that wasn't fetched in full, and that can change.
	shallow, ok := r.shared("shallow")
	return said.String() + "\x00\x00" + shallow, ok
}

// Read simple revisions and root files directly. Reuse the same pack
// indexes for the commit, its tree and the requested blob.
func (r Repo) read(args []string) (string, bool) {
	if len(args) == 5 && args[0] == "for-each-ref" && args[1] == "--sort=-committerdate" && args[2] == markerFormat {
		return r.readMarkers(args[3:]...)
	}
	if args[0] == "log" {
		return r.localLog(args[1:])
	}
	if args[0] == "ls-tree" && layoutListing(args[1:]) {
		return r.treeNames(args[4])
	}
	if args[0] != "rev-parse" && args[0] != "cat-file" {
		return "", false
	}
	rev := args[len(args)-1]
	i := strings.IndexAny(rev, ":^~")
	if i < 0 {
		return "", false
	}
	name, rest := rev[:i], rev[i:]
	if !isID(name) {
		_, name = r.resolve(name)
	}
	dirs, ok := r.gitDirs()
	if !ok {
		return "", false
	}
	reader := git.ObjectReader{Dirs: dirs}
	defer reader.Close()
	kind, content, ok := reader.Read(name)
	if args[0] == "rev-parse" && strings.HasPrefix(rest, "^1^") && kind == "commit" {
		_, parents, ok := commitLinks(content)
		if !ok || len(parents) == 0 {
			return "", false
		}
		name, rest = parents[0], rest[2:]
		kind, content, ok = reader.Read(name)
		if !ok || kind != "commit" {
			return "", false
		}
	}
	if !ok {
		return "", false
	}
	tree := name
	if kind == "commit" {
		line, _, _ := bytes.Cut(content, []byte("\n"))
		tree = strings.TrimPrefix(string(line), "tree ")
	} else if kind != "tree" {
		return "", false
	}
	path, ok := strings.CutPrefix(rest, ":")
	switch {
	case args[0] == "rev-parse" && rest == "^{commit}" && kind == "commit":
		return name, true
	case args[0] == "rev-parse" && rest == "^{tree}":
		return tree, true
	case !ok || path == "" || strings.Contains(path, "/"):
		return "", false
	}
	if kind != "tree" {
		if kind, content, ok = reader.Read(tree); !ok || kind != "tree" {
			return "", false
		}
	}
	id, ok := git.TreeEntry(content, len(tree), path)
	if !ok {
		return "", false
	}
	if args[0] == "rev-parse" {
		return id, len(args) == 3 || len(args) == 4 && args[2] == "--quiet"
	}
	kind, content, ok = reader.Read(id)
	return strings.TrimRight(string(content), "\n"), ok && kind == "blob"
}

func (r Repo) object(id string) (kind string, content []byte, ok bool) {
	dirs, ok := r.gitDirs()
	if !ok {
		return "", nil, false
	}
	return git.LooseObject(dirs.Common, id)
}

func (r Repo) shared(name string) (string, bool) {
	dirs, ok := r.gitDirs()
	if !ok {
		return "", false
	}
	return dirs.Shared(name)
}

func (r Repo) gitDirs() (git.Directories, bool) {
	a := r.answers()
	a.mu.Lock()
	dirs := a.dirs
	a.mu.Unlock()
	if dirs.Common != "" {
		return dirs, true
	}
	dirs, ok := r.commands().Directories(context.Background())
	if !ok {
		return git.Directories{}, false
	}
	a.mu.Lock()
	a.dirs = dirs
	a.mu.Unlock()
	return dirs, true
}

// refs returns the current view or reads a fresh snapshot.
func (r Repo) refs(under ...string) (git.RefSnapshot, bool) {
	if r.view != nil {
		return *r.view, true
	}
	dirs, ok := r.gitDirs()
	if !ok {
		return nil, false
	}
	return dirs.ReadRefs(under...)
}

// resolve prefers the caller's snapshot. For live reads, most revisions
// name just one file, even in a repository with thousands of branches.
func (r Repo) resolve(name string) (git.Ref, string) {
	if r.view != nil {
		return r.view.Resolve(name)
	}
	if name == "HEAD" || strings.HasPrefix(name, "refs/") {
		if dirs, ok := r.gitDirs(); ok {
			if ref, id := dirs.ResolveRef(name); id != "" {
				return ref, id
			}
		}
	}
	refs, _ := r.refs()
	return refs.Resolve(name)
}

func (r Repo) refList(under ...string) (string, bool) {
	if r.view != nil {
		return r.view.List(under...), true
	}
	dirs, ok := r.gitDirs()
	if !ok {
		return "", false
	}
	return dirs.ListRefs(under...)
}

// listRefs also supports repositories with other storage formats.
func (r Repo) listRefs(under ...string) (string, error) {
	if list, ok := r.refList(under...); ok {
		return list, nil
	}
	out, err := r.run(append([]string{"for-each-ref", "--format=%(objectname) %(refname)"}, under...)...)
	if out != "" {
		out += "\n"
	}
	return out, err
}

// ref returns what a ref holds, by its full name. It is empty if there is no such ref.
func (r Repo) ref(name string) (string, error) {
	if r.view != nil {
		return r.view.ID(name), nil
	}
	// A loose ref wins over a packed one. Read packed-refs second, since
	// Git packs a ref before removing its loose file. Leave symbolic refs
	// and other storage formats to the usual resolver.
	if id, ok := r.singleRef(name); ok {
		return id, nil
	}
	out, err := r.listRefs(name)
	for line := range strings.Lines(out) {
		if id, found, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " "); found == name {
			return id, err
		}
	}
	return "", err
}

func (r Repo) singleRef(name string) (string, bool) {
	dirs, ok := r.gitDirs()
	if !ok {
		return "", false
	}
	return dirs.ReadRef(git.Ref(name))
}

// isID says whether a revision is the full id of an object, rather than a name that can
// come to mean another one.
func isID(rev string) bool {
	return git.IsID(rev)
}
