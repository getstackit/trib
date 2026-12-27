package server

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/getstackit/trib/internal/engine"
)

//go:generate go run ./names web/names.js

// Names is the page's script with what the places of work are called.
func Names() string {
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
	return b.String()
}
