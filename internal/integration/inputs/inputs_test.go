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
	if len(with) == 0 {
		t.Fatalf("trib.go.json needs a package to include in %q", patterns)
	}
	var names, no []string
	for _, p := range list(t, append([]string{"--"}, with...)...) {
		names = append(names, p.ImportPath)
	}
	if len(without) > 0 {
		for _, p := range list(t, append([]string{"--"}, without...)...) {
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
	data, err = os.ReadFile(filepath.Join(root, "trib.go.json"))
	if err != nil {
		t.Fatal(err)
	}
	var packagesOf map[string][]string
	if err := json.Unmarshal(data, &packagesOf); err != nil {
		t.Fatalf("trib.go.json: %v", err)
	}
	for name, packages := range packagesOf {
		if _, ok := c.Checks[name]; !ok {
			t.Errorf("trib.go.json names unknown check %q", name)
		}
		if packages == nil {
			t.Errorf("trib.go.json needs an array for %s, with [] for no Go packages", name)
		}
	}
	tested := map[string]bool{} // files of tests that some check runs
	for name, check := range c.Checks {
		packages, known := packagesOf[name]
		if len(check.Files) == 0 {
			continue
		}
		if !known {
			t.Errorf("%s has files of its own. List its Go packages in trib.go.json or use [] for none", name)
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
				if name != "static-analysis" && !slices.ContainsFunc(tests, func(f string) bool { return !gets(path.Join(dir, f)) }) {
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
	template, hasTemplate := c.Checks["railway-template"]
	railway := sees(template.Files)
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
		if strings.HasSuffix(rel, ".test.mjs") {
			if strings.HasPrefix(rel, "deploy/railway/") {
				tested[rel] = hasTemplate && railway(rel)
			} else {
				tested[rel] = page(rel)
			}
		}
		if (strings.HasSuffix(rel, "_test.go") || strings.HasSuffix(rel, ".test.mjs")) && !tested[rel] {
			t.Errorf("no check runs the tests in %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
