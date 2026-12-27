// Package doc checks documents against the code.
package doc

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// EVENTS.md lists every kind of event and every field of one, and none that is gone.
func TestEventsAreDocumented(t *testing.T) {
	kinds, fields := declaredEvents(t)
	text, err := os.ReadFile("../EVENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	var kindsHere, fieldsHere, used []string
	table := ""
	for line := range strings.Lines(string(text)) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if !strings.HasPrefix(line, "|") {
			table = ""
			continue
		}
		if table == "" {
			table = strings.TrimSpace(cells[0]) + "/" + strings.TrimSpace(cells[len(cells)-1])
			continue
		}
		names := quoted(cells[0])
		if len(names) == 0 {
			continue // the line below the headings
		}
		switch table {
		case "Kind/Fields":
			kindsHere = append(kindsHere, names...)
			for _, field := range quoted(cells[len(cells)-1]) {
				used = append(used, field)
				if !slices.Contains(fields, field) {
					t.Errorf("EVENTS.md says that %s has %q, which no event has", names[0], field)
				}
			}
		case "Field/What it says":
			fieldsHere = append(fieldsHere, names...)
		}
	}
	compare(t, "kind", kinds, kindsHere)
	compare(t, "field", fields, fieldsHere)
	for _, field := range fields {
		if !slices.Contains(used, field) && !slices.Contains([]string{"n", "time", "kind", "changes", "writers"}, field) {
			t.Errorf("EVENTS.md doesn't say which kinds have the field %q", field)
		}
	}
}

func compare(t *testing.T, what string, code, document []string) {
	t.Helper()
	for _, name := range code {
		if !slices.Contains(document, name) {
			t.Errorf("EVENTS.md lacks the %s %q from internal/engine/events.go", what, name)
		}
	}
	for i, name := range document {
		if !slices.Contains(code, name) {
			t.Errorf("EVENTS.md has the %s %q, which isn't in internal/engine/events.go", what, name)
		}
		if slices.Contains(document[:i], name) {
			t.Errorf("EVENTS.md has the %s %q twice", what, name)
		}
	}
}

var code = regexp.MustCompile("`([^`]+)`")

func quoted(cell string) (names []string) {
	for _, m := range code.FindAllStringSubmatch(cell, -1) {
		names = append(names, m[1])
	}
	return names
}

// declaredEvents reads the source, so that this needs neither the engine nor a list of the kinds.
func declaredEvents(t *testing.T) (kinds, fields []string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../internal/engine/events.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range file.Decls {
		group, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range group.Specs {
			switch spec := spec.(type) {
			case *ast.ValueSpec:
				if group.Tok != token.CONST || !spec.Names[0].IsExported() {
					continue
				}
				value, ok := spec.Values[0].(*ast.BasicLit)
				if !ok {
					t.Fatalf("%s in events.go isn't a plain text", spec.Names[0])
				}
				kinds = append(kinds, unquote(t, value))
			case *ast.TypeSpec:
				event, ok := spec.Type.(*ast.StructType)
				if !ok || spec.Name.Name != "Event" {
					continue
				}
				for _, f := range event.Fields.List {
					if f.Tag == nil {
						continue // it isn't written down
					}
					name, _, _ := strings.Cut(reflect.StructTag(unquote(t, f.Tag)).Get("json"), ",")
					fields = append(fields, name)
				}
			}
		}
	}
	if len(kinds) == 0 || len(fields) == 0 {
		t.Fatal("found no events in events.go")
	}
	return kinds, fields
}

func unquote(t *testing.T, literal *ast.BasicLit) string {
	t.Helper()
	text, err := strconv.Unquote(literal.Value)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
