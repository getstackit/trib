package engine

import (
	"io/fs"
	"path"
	"slices"
	"strings"
)

// A snapshot already has all the stage-zero paths. Handle literal files
// and directories, dir/*.ext and dir/**/*.ext here. Let Git handle every
// other pathspec and diagnose missing inputs and empty selections.
// On fallback the second result lists the patterns Git may still need to
// diagnose individually, starting at the first unconfirmed match.
func (index *fileIndex) simpleMatches(patterns []string) ([]bool, []string) {
	if index.matches == nil || len(patterns) == 0 || len(patterns) > 32 || !defaultPathspecs() {
		return nil, patterns
	}
	specs := make([]simplePath, 0, len(patterns))
	onlyExclusions := true
	for _, pattern := range patterns {
		spec, ok := simplePattern(pattern)
		if !ok {
			return nil, patterns
		}
		onlyExclusions = onlyExclusions && spec.exclude
		specs = append(specs, spec)
	}

	seen := make([]bool, len(specs))
	matched := make([]bool, len(index.all))
	for pos, row := range index.all {
		if strings.HasPrefix(row, "160000 ") {
			return nil, patterns // leave submodule pathspecs to Git
		}
		_, file, _ := strings.Cut(row, "\t")
		// ls-tree would include these directories whole, whereas
		// ls-files treats the metadata as individual files.
		if strings.Contains(file, ".gitignore/") || strings.Contains(file, ".gitattributes/") {
			return nil, patterns
		}
		keep := onlyExclusions
		for i, spec := range specs {
			if !spec.matches(file) {
				continue
			}
			if spec.exclude {
				keep = false
				break
			}
			seen[i], keep = true, true
		}
		matched[pos] = keep
	}
	for i, spec := range specs {
		if !spec.exclude && !seen[i] {
			return nil, patterns[i:]
		}
	}
	if !slices.Contains(matched, true) {
		return nil, nil
	}
	return matched, nil
}

type simplePath struct {
	prefix, suffix           string
	glob, recursive, exclude bool
}

func simplePattern(pattern string) (simplePath, bool) {
	p, exclude := strings.CutPrefix(pattern, "!")
	if !fs.ValidPath(p) || p == "." || strings.ContainsAny(p, "\x00:?[\\") {
		return simplePath{}, false
	}
	spec := simplePath{prefix: p, exclude: exclude}
	if !strings.Contains(p, "*") {
		return spec, true
	}
	dir, leaf := path.Split(p)
	spec.suffix, spec.glob = strings.CutPrefix(leaf, "*")
	spec.prefix, spec.recursive = strings.CutSuffix(dir, "**/")
	if !spec.glob || strings.Contains(spec.suffix, "*") || strings.Contains(spec.prefix, "*") ||
		(spec.prefix != "" && !strings.HasSuffix(spec.prefix, "/")) {
		return simplePath{}, false
	}
	return spec, true
}

func (p simplePath) matches(file string) bool {
	rest, ok := strings.CutPrefix(file, p.prefix)
	if !ok {
		return false
	}
	if !p.glob {
		return rest == "" || rest[0] == '/'
	}
	return strings.HasSuffix(rest, p.suffix) && (p.recursive || !strings.Contains(rest, "/"))
}
