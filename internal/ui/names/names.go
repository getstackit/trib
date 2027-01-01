package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/ui"
)

// names is the page's script with what the places of work are called.
func names() string {
	var b strings.Builder
	b.WriteString("// What the places of work are called, by what the code calls them. go generate writes this from\n" +
		"// internal/engine/places.go, so change that instead. `one` is said of a single piece of work.\n" +
		"export const names = {\n")
	for _, p := range engine.Places() {
		var path string
		former := []string{}
		if p.Listed {
			path, former = p.Path(), append(former, p.Former...)
		}
		old, _ := json.Marshal(former) // a list of strings can't fail
		fmt.Fprintf(&b, "  %s: { name: %q, one: %q, path: %q, former: %s },\n", p.Key, p.Name, p.Piece(), path, old)
	}
	b.WriteString("};\n")
	b.WriteString("\n// Dashboard paths from internal/ui/routes.go.\n")
	for _, group := range []struct {
		name  string
		paths map[string]string
	}{{"places", ui.Places}, {"kinds", ui.Kinds}, {"former", ui.FormerPlaces}} {
		data, _ := json.Marshal(group.paths)
		fmt.Fprintf(&b, "export const %s = %s;\n", group.name, data)
	}
	fmt.Fprintf(&b, "\n// Promotion answer size from internal/engine/promote.go.\nexport const maxPromotionAnswerBytes = %d;\n", engine.MaxPromotionAnswerBytes)
	return b.String()
}
