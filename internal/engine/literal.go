package engine

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/git"
)

// Leave globbing, exclusions and unusual pathspecs to Git's index matcher.
func literalPaths(patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	for _, p := range patterns {
		if p == "" || strings.HasPrefix(p, "!") || strings.HasSuffix(p, "/") || strings.ContainsAny(p, ":*?[\\") {
			return false
		}
	}
	return true
}

// ls-tree already produces the format update-index --index-info takes.
// Include the Git metadata in each parent directory just as the index matcher does.
func (r Repo) literalEntries(tree string, patterns []string) (string, string, error) {
	args := []string{"ls-tree", "-rz", "--full-tree", tree, "--"}
	paths := map[string]bool{}
	for _, p := range patterns {
		paths[p] = true
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			paths[path.Join(dir, ".gitignore")] = true
			paths[path.Join(dir, ".gitattributes")] = true
			if dir == "." || path.Dir(dir) == dir {
				break
			}
		}
	}
	args = append(args, slices.Sorted(maps.Keys(paths))...)
	entries, err := r.run(args...)
	if err != nil {
		return "", "", err
	}
	found := map[string]bool{}
	for e := range strings.SplitSeq(strings.TrimSuffix(entries, "\x00"), "\x00") {
		if e == "" {
			continue
		}
		_, file, ok := strings.Cut(e, "\t")
		if !ok {
			return "", "", fmt.Errorf("unexpected git ls-tree entry %q", e)
		}
		for name := file; name != "."; name = path.Dir(name) {
			found[name] = true
		}
	}
	for _, p := range patterns {
		if !found[p] {
			return "", fmt.Sprintf("nothing matches %q", p), nil
		}
	}
	return entries, "", nil
}

// Copy entries in Git's own order and keep the IDs of
// unchanged subtrees. All changed directories travel to Git in one pack.
// If any path is uncertain, use ls-tree for the whole selection instead.
func (r Repo) nativeSubset(tree string, patterns []string, cache subsetCache) (string, bool, error) {
	if !isID(tree) || os.Getenv("GIT_ICASE_PATHSPECS") != "" || os.Getenv("GIT_REPLACE_REF_BASE") != "" {
		return "", false, nil
	}
	if refs, ok := (Repo{Dir: r.Dir}).refList("refs/replace/"); !ok || refs != "" {
		return "", false, nil
	}
	dirs, ok := r.gitDirs()
	if !ok {
		return "", false, nil
	}
	s := treeSelection{batch: objectBatch{repo: r}, paths: map[string]bool{}, dirs: map[string]bool{}}
	s.reader.Dirs = dirs
	defer s.reader.Close()
	for _, p := range patterns {
		if !fs.ValidPath(p) || p == "." {
			return "", false, nil
		}
		s.paths[p] = false
		for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
			s.dirs[dir] = true
		}
	}
	raw, _ := hex.DecodeString(tree)
	id, ok := s.filter(raw, "", false)
	if !ok || s.matched != len(s.paths) {
		return "", false, nil
	}
	// A different source tree can select the same files.
	subset := hex.EncodeToString(id)
	if cache[subset] == "" {
		if err := s.batch.store(context.Background()); err != nil {
			return "", true, err
		}
		cache[subset] = subset
	}
	return subset, true, nil
}

type treeSelection struct {
	reader           git.ObjectReader
	batch            objectBatch
	paths            map[string]bool // requested paths and whether each matched
	dirs             map[string]bool // directories leading to them
	visited, matched int
}

func (s *treeSelection) filter(tree []byte, prefix string, whole bool) ([]byte, bool) {
	// Bound speculative reads for large directories.
	s.visited++
	if s.visited > 32 {
		return nil, false
	}
	kind, data, ok := s.reader.Read(hex.EncodeToString(tree))
	if !ok || kind != "tree" || len(data) == 0 {
		return nil, false
	}
	var out bytes.Buffer
	for rest := data; len(rest) > 0; {
		mode, name, raw, next, ok := git.NextTreeEntry(rest, len(tree)*2)
		if !ok {
			return nil, false
		}
		entry := rest[:len(rest)-len(next)]
		rest = next
		file := prefix + name
		found, want := s.paths[file]
		if want && !found {
			s.matched++
			s.paths[file] = true
		}
		metadata := name == ".gitignore" || name == ".gitattributes"
		if !whole && !want && !s.dirs[file] && !metadata {
			continue
		}
		switch mode {
		case "100644", "100755", "120000", "160000":
		case "40000":
			if metadata {
				return nil, false
			}
			child, ok := s.filter(raw, file+"/", whole || want)
			if !ok {
				return nil, false
			}
			if !whole {
				out.Write(entry[:len(entry)-len(raw)])
				out.Write(child)
				continue
			}
		default:
			return nil, false
		}
		if !whole {
			out.Write(entry)
		}
	}
	if whole || bytes.Equal(out.Bytes(), data) {
		return tree, true
	}
	id := s.batch.add(2, "tree", out.Bytes())
	return id, len(id) == len(tree)
}
