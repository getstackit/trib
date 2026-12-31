// Package inputs has no code. Its test compares the files that each check gets with those that
// its Go packages are made of.
package inputs

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/config"
)

const root = "../../.."

// packagesOf says which packages a check builds and tests. A check with files of its own has to
// be here, even if it has none.
var packagesOf = map[string][]string{
	"format":             nil,
	"formal":             nil,
	"formal-soak":        nil,
	"formal-conformance": {"./internal/engine"},
	"docs":               nil,
	"other-projects":     {"./internal/integration/readable"},
	"inputs":             {"./internal/integration/inputs"},
	"static-analysis":    {"./..."},
	"test":               {"./internal/engine"},
	"test-2":             {"./internal/engine"},
	"test-3":             {"./internal/engine"},
	"test-4":             {"./internal/engine"},
	"races":              {"./internal/engine"},
	"soak":               {"./internal/engine"},
	"test-adapters":      {"./adapters/..."},
	"events-doc":         {"./doc"},
	"quickstart":         {"./internal/integration/quickstart"},
	"page":               {"./internal/ui/design"},
	"test-packages":      {"./...", "!./internal/engine", "!./adapters/...", "!./doc", "!./internal/integration/inputs", "!./internal/integration/quickstart"},
}

type goPackage struct {
	ImportPath, Dir, ForTest                             string
	Standard                                             bool
	GoFiles, TestGoFiles, XTestGoFiles                   []string
	EmbedPatterns, TestEmbedPatterns, XTestEmbedPatterns []string
	EmbedFiles, TestEmbedFiles, XTestEmbedFiles          []string
}

var listed = map[string][]goPackage{}

func list(t *testing.T, args ...string) (found []goPackage) {
	t.Helper()
	key := strings.Join(args, " ")
	if found, ok := listed[key]; ok {
		return found
	}
	defer func() { listed[key] = found }()
	cmd := exec.Command("go", append([]string{"list", "-e", "-json"}, args...)...)
	cmd.Dir, cmd.Stderr = root, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	for d := json.NewDecoder(strings.NewReader(string(out))); ; {
		var p goPackage
		if err := d.Decode(&p); errors.Is(err, io.EOF) {
			return found
		} else if err != nil {
			t.Fatal(err)
		}
		found = append(found, p)
	}
}

// named resolves the packages of a check. Those with a ! are left out.
func named(t *testing.T, patterns []string) []string {
	t.Helper()
	var with, without []string
	for _, p := range patterns {
		if left, ok := strings.CutPrefix(p, "!"); ok {
			without = append(without, left)
		} else {
			with = append(with, p)
		}
	}
	var names, no []string
	for _, p := range list(t, with...) {
		names = append(names, p.ImportPath)
	}
	if len(without) > 0 {
		for _, p := range list(t, without...) {
			no = append(no, p.ImportPath)
		}
	}
	return slices.DeleteFunc(names, func(name string) bool { return slices.Contains(no, name) })
}

// sees works like the patterns in trib.yaml, see doc/src/checks.md.
func sees(patterns []string) func(file string) bool {
	var with, without []*regexp.Regexp
	for _, p := range patterns {
		p, no := strings.CutPrefix(p, "!")
		p = regexp.QuoteMeta(p)
		p = strings.ReplaceAll(p, `\*\*/`, `(.*/)?`)
		p = strings.ReplaceAll(p, `\*\*`, `.*`)
		p = strings.ReplaceAll(p, `\*`, `[^/]*`)
		re := regexp.MustCompile("^" + p + "(/.*)?$")
		if no {
			without = append(without, re)
		} else {
			with = append(with, re)
		}
	}
	return func(file string) bool {
		match := func(re *regexp.Regexp) bool { return re.MatchString(file) }
		return (len(with) == 0 || slices.ContainsFunc(with, match)) && !slices.ContainsFunc(without, match)
	}
}

// A check only gets the files that trib.yaml names for it. Without one it needs, it fails with
// a message that reads as if the file weren't there at all, and only once it runs.
func TestChecksGetTheFilesTheyNeed(t *testing.T) {
	top, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "trib.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	tested := map[string]bool{} // files of tests that some check runs
	for name, check := range c.Checks {
		packages, known := packagesOf[string(name)]
		if len(check.Files) == 0 {
			continue
		}
		if !known {
			t.Errorf("%s has files of its own; say in packagesOf here which Go packages it needs, or that it needs none", name)
			continue
		}
		if len(packages) == 0 {
			continue
		}
		gets := sees(check.Files)
		names := named(t, packages)
		for _, p := range list(t, append([]string{"-deps", "-test"}, names...)...) {
			dir, err := filepath.Rel(top, p.Dir)
			if err != nil || p.Standard || strings.HasPrefix(dir, "..") || strings.HasSuffix(p.ImportPath, ".test") {
				continue
			}
			dir = filepath.ToSlash(dir)
			files, patterns, embedded := p.GoFiles, p.EmbedPatterns, p.EmbedFiles
			if slices.Contains(names, p.ImportPath) { // the others are only imported, without their tests
				tests := slices.Concat(p.TestGoFiles, p.XTestGoFiles)
				if string(name) != "static-analysis" && !slices.ContainsFunc(tests, func(f string) bool { return !gets(path.Join(dir, f)) }) {
					for _, f := range tests {
						tested[path.Join(dir, f)] = true
					}
				}
			}
			for _, f := range files {
				if f = path.Join(dir, f); !path.IsAbs(f) && !gets(f) {
					t.Errorf("%s needs %s, which its files in trib.yaml leave out", name, f)
				}
			}
			// Go wants a file for each pattern. What is in it hardly ever matters to a check.
			for _, pattern := range patterns {
				pattern = strings.TrimPrefix(pattern, "all:")
				if !slices.ContainsFunc(embedded, func(f string) bool {
					ok, err := path.Match(pattern, f)
					return (ok && err == nil || strings.HasPrefix(f, pattern+"/")) && gets(path.Join(dir, f))
				}) {
					t.Errorf("%s needs a file for go:embed %s in %s, and its files in trib.yaml have none", name, pattern, dir)
				}
			}
		}
	}

	page := sees(c.Checks["page"].Files)
	err = filepath.WalkDir(root, func(file string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasSuffix(rel, "_test.go") && !tested[rel] || strings.HasSuffix(rel, ".test.mjs") && !page(rel) {
			t.Errorf("no check runs the tests in %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
