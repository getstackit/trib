package adapter

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Which tools a team uses is only known to the adapters. trib itself can't depend on one.
func TestTheCoreNamesNoTool(t *testing.T) {
	tools := regexp.MustCompile(`(?i)stackit|github|gitlab|railway|octopus|mergiraf|refs/pull/`)
	allowed := []string{
		"github.com/getstackit/trib",                     // where trib is
		"ghcr.io/getstackit/trib-worker",                 // its image for workers
		"getstackit.github.io/trib/",                     // its docs
		"github.com/BurntSushi/toml",                     // a library, by where it is
		"github.com/go-git/go-billy/v6/osfs",             // filesystem for Git objects
		"github.com/go-git/go-git/v6/plumbing",           // Git object names
		"github.com/go-git/go-git/v6/storage/filesystem", // Git pack reader
		"github.com/charmbracelet/x/ansi",                // terminal text, also a library
		"trib adapter check forge github",                // an example of a command
		"trib-forge-github",                              // what that runs
		`"x-github-event": "push"`,                       // what any adapter is tried with
	}
	eachLineOfTheCore(t, func(at, line string) {
		text := line
		for _, ok := range allowed {
			text = strings.ReplaceAll(text, ok, "")
		}
		if tool := tools.FindString(text); tool != "" {
			t.Errorf("%s names %s, which belongs in an adapter: %s", at, tool, strings.TrimSpace(line))
		}
	})
}

// trib is one of the projects that use trib, so what its own trib.yaml calls things means nothing
// to the core. Only names of several words count: "test" or "production" could be about anything.
func TestTheCoreNamesNothingOfOurOwnProject(t *testing.T) {
	data, err := os.ReadFile("../trib.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var ours struct {
		Checks map[string]any
		Stages []struct {
			Name string
			Asks []string
		}
	}
	if err := yaml.Unmarshal(data, &ours); err != nil {
		t.Fatal(err)
	}
	names := slices.Collect(maps.Keys(ours.Checks))
	for _, s := range ours.Stages {
		names = append(append(names, s.Name), s.Asks...)
	}
	names = slices.DeleteFunc(names, func(name string) bool { return !strings.ContainsAny(name, "-_") })
	for _, name := range []string{"static-analysis", "stable_version"} {
		if !slices.Contains(names, name) {
			t.Fatalf("trib.yaml has no %s, so this may not read it right: %q", name, names)
		}
	}
	eachLineOfTheCore(t, func(at, line string) {
		if strings.Contains(at, "/components/") {
			return // examples, with made-up data
		}
		for _, name := range names {
			for _, quote := range []string{`"`, "'", "`"} {
				if strings.Contains(line, quote+name+quote) {
					t.Errorf("%s treats %s of our own trib.yaml as special: %s", at, name, strings.TrimSpace(line))
				}
			}
			if strings.Contains(line, "."+name) { // a field in JavaScript
				t.Errorf("%s treats %s of our own trib.yaml as special: %s", at, name, strings.TrimSpace(line))
			}
		}
	})
}

// eachLineOfTheCore calls look with every line that trib is built from, apart from comments and tests.
func eachLineOfTheCore(t *testing.T, look func(at, line string)) {
	t.Helper()
	seen := 0
	for _, dir := range []string{"../internal", "../apps"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && (d.Name() == "vendor" || d.Name() == "node_modules") {
				return fs.SkipDir // made by others
			}
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, ".test.mjs") {
				return err
			}
			switch filepath.Ext(path) {
			case ".go", ".js", ".html":
			default:
				return nil
			}
			seen++
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			number := 0
			for line := range strings.Lines(string(data)) {
				number++
				if !strings.HasPrefix(strings.TrimSpace(line), "//") {
					look(fmt.Sprintf("%s:%d", filepath.ToSlash(path), number), line)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen < 20 {
		t.Errorf("only looked at %d files", seen)
	}
}
