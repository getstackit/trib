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
	reasons := constants(t, "reasons.go")
	text, err := os.ReadFile("../EVENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	var kindsHere, fieldsHere, reasonsHere, used []string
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
		case "Reason/Meaning":
			reasonsHere = append(reasonsHere, names...)
		}
	}
	compare(t, "kind", kinds, kindsHere)
	compare(t, "field", fields, fieldsHere)
	compare(t, "reason", reasons, reasonsHere)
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
			t.Errorf("EVENTS.md lacks the %s %q from the code", what, name)
		}
	}
	for i, name := range document {
		if !slices.Contains(code, name) {
			t.Errorf("EVENTS.md has the %s %q, which isn't in the code", what, name)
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

// declarations reads the source, so that this needs neither the engine nor a list of the kinds.
func declarations(t *testing.T, name string) (specs []ast.Spec) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../internal/engine/"+name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range file.Decls {
		if group, ok := d.(*ast.GenDecl); ok && (group.Tok == token.CONST || group.Tok == token.TYPE) {
			specs = append(specs, group.Specs...)
		}
	}
	return specs
}

// constants returns the texts of a file's exported constants.
func constants(t *testing.T, name string) (values []string) {
	t.Helper()
	for _, spec := range declarations(t, name) {
		c, ok := spec.(*ast.ValueSpec)
		if !ok || !c.Names[0].IsExported() {
			continue
		}
		value, ok := c.Values[0].(*ast.BasicLit)
		if !ok {
			t.Fatalf("%s in %s isn't a plain text", c.Names[0], name)
		}
		values = append(values, unquote(t, value))
	}
	if len(values) == 0 {
		t.Fatalf("found nothing in %s", name)
	}
	return values
}

func declaredEvents(t *testing.T) (kinds, fields []string) {
	t.Helper()
	for _, spec := range declarations(t, "events.go") {
		event, ok := spec.(*ast.TypeSpec)
		if !ok || event.Name.Name != "Event" {
			continue
		}
		for _, f := range event.Type.(*ast.StructType).Fields.List {
			if f.Tag == nil {
				continue // it isn't written down
			}
			name, _, _ := strings.Cut(reflect.StructTag(unquote(t, f.Tag)).Get("json"), ",")
			fields = append(fields, name)
		}
	}
	return constants(t, "events.go"), fields
}

func unquote(t *testing.T, literal *ast.BasicLit) string {
	t.Helper()
	text, err := strconv.Unquote(literal.Value)
	if err != nil {
		t.Fatal(err)
	}
	return text
}
