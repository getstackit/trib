package design

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Check the page's static imports, including the gallery. The diff library
// is generated separately and loaded on demand.
func TestPageImports(t *testing.T) {
	files := os.DirFS("../web")
	imports := regexp.MustCompile(`(?m)^\s*(?:import|export)\s+(?:[^;"']*?\s+from\s+)?["'](\.[^"']+)["']`)
	done := map[string]bool{}
	var visit func(string, []string)
	visit = func(name string, stack []string) {
		if done[name] {
			return
		}
		if i := slices.Index(stack, name); i >= 0 {
			t.Errorf("circular import: %s", strings.Join(append(stack[i:], name), " -> "))
			return
		}
		source, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range imports.FindAllSubmatch(source, -1) {
			visit(path.Join(path.Dir(name), string(match[1])), append(stack, name))
		}
		done[name] = true
	}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(name, ".js") && !strings.HasPrefix(name, "vendor/") {
			visit(name, nil)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Nothing else notices an example that people never get to see.
func TestPageListsItsExamples(t *testing.T) {
	list, err := os.ReadFile("../web/components/components.js")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("../web/components/examples/*.js")
	if err != nil || len(files) < 10 {
		t.Fatalf("found %d examples: %v", len(files), err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".js")
		if name != "tools" && !strings.Contains(string(list), `"`+name+`",`) {
			t.Errorf("components.js doesn't list %q", name)
		}
	}
}

// A new file of styles, or a new view, does nothing until another file names it.
func TestPageUsesItsFiles(t *testing.T) {
	texts := map[string]string{}
	for _, dir := range []string{"../web", "../host"} {
		err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.Contains(name, "/vendor/") {
				return err
			}
			if ext := path.Ext(name); ext == ".js" || ext == ".css" || ext == ".html" {
				text, err := os.ReadFile(name)
				texts[name] = string(text)
				return err
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for name := range texts {
		base := path.Base(name)
		if path.Ext(name) == ".html" || strings.Contains(name, "/examples/") || strings.Contains(name, "/journeys/") {
			continue // pages, and what TestPageListsItsExamples and TestPageDesign look for
		}
		used := false
		for other, text := range texts {
			used = used || other != name && strings.Contains(text, base)
		}
		if !used {
			t.Errorf("no other file names %s", name)
		}
	}
}
