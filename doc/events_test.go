// Package doc checks documents against the code.
package doc

import (
	"encoding/json"
	"fmt"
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

// What trib keeps for itself. The commands and the page leave it out.
var internalEvents = []string{"noted", "changes", "writers", "known", "receipts"}

// EVENTS.md lists every kind of event and every field of one, and none that is gone.
func TestEventsAreDocumented(t *testing.T) {
	kinds, fields := declaredEvents(t)
	internal := func(name string) bool { return slices.Contains(internalEvents, name) }
	kinds, fields = slices.DeleteFunc(kinds, internal), slices.DeleteFunc(fields, internal)
	reasons := constants(t, "reasons.go")
	text, err := os.ReadFile("../EVENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	var kindsHere, fieldsHere, reasonsHere, used []string
	perKind := map[string][]string{}
	states := map[string][]string{}
	var current []string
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
		if table == "Kind/Meaning" && len(cells) == 3 {
			if len(names) > 0 {
				current = names
			}
			for _, kind := range current {
				states[kind] = append(states[kind], quoted(cells[1])...)
			}
			continue
		}
		if len(names) == 0 {
			continue // the line below the headings
		}
		switch table {
		case "Kind/Fields":
			kindsHere = append(kindsHere, names...)
			perKind[names[0]] = quoted(cells[len(cells)-1])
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
	compare(t, "run outcome", constants(t, "run.go"), states["run-ended"])
	var promotions []string
	for _, spec := range declarations(t, "promote.go") {
		if v, ok := spec.(*ast.ValueSpec); ok && strings.HasPrefix(v.Names[0].Name, "PromotionState") {
			promotions = append(promotions, unquote(t, v.Values[0].(*ast.BasicLit)))
		}
	}
	compare(t, "promotion state", promotions, states["promotion-changed"])
	compare(t, "hold state", []string{"aside"}, states["work-held"])
	compare(t, "review state", []string{"approved", "sent back"}, states["pull-reviewed"])
	compare(t, "pull outcome", []string{"merged", "closed"}, states["pull-closed"])
	for _, k := range []string{"queue-paused", "queue-resumed"} {
		compare(t, k+" state", []string{"landing", "new"}, states[k])
	}
	for kind, fields := range perKind {
		if slices.Contains(fields, "state") != (len(states[kind]) > 0) {
			t.Errorf("state table disagrees with fields for %s", kind)
		}
	}
	checkExamples(t, string(text), perKind, states, reasons)
	compare(t, "field", fields, fieldsHere)
	compare(t, "reason", reasons, reasonsHere)
	for _, field := range fields {
		if !slices.Contains(used, field) && !slices.Contains([]string{"n", "time", "kind"}, field) {
			t.Errorf("EVENTS.md doesn't say which kinds have the field %q", field)
		}
	}
}

func compare(t *testing.T, what string, code, document []string) {
	t.Helper()
	for _, name := range code {
		if !slices.Contains(document, name) {
			t.Errorf("EVENTS.md lacks the %s %q from the code. Say there when it is written and what it means", what, name)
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

// Check each example against its own kind. A field valid on another
// event (such as a landing's commit vs a run's commits) is still wrong.
func checkExamples(t *testing.T, text string, fields, states map[string][]string, reasons []string) {
	t.Helper()
	lines := 0
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		lines++
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		kind, _ := e["kind"].(string)
		if _, ok := fields[kind]; !ok {
			t.Errorf("unknown kind %q in %s", kind, line)
		}
		if kind == "run-started" {
			branches, _ := e["branches"].([]any)
			commits, _ := e["commits"].([]any)
			landings, _ := e["landings"].([]any)
			if len(branches) == 0 || len(branches) != len(commits) || len(branches) != len(landings) {
				t.Errorf("run-started needs a commit and landing for each branch in %s", line)
			}
		}
		for key := range e {
			if key != "kind" && key != "time" && key != "n" && !slices.Contains(fields[kind], key) {
				t.Errorf("%s example has undocumented field %s", kind, key)
			}
		}
		if v, ok := e["state"]; ok && !slices.Contains(states[kind], fmt.Sprint(v)) {
			t.Errorf("unknown %s state %v", kind, v)
		}
		if v, ok := e["reason"]; ok && !slices.Contains(reasons, fmt.Sprint(v)) {
			t.Errorf("unknown %s reason %v", kind, v)
		}
	}
	if lines == 0 {
		t.Fatal("no event examples")
	}
}
