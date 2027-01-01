package git

import (
	"slices"
	"strings"
)

// RefSnapshot records object IDs and symbolic targets, including HEAD.
// Treat a snapshot as read-only once shared.
type RefSnapshot map[string]string

// IsBranch identifies local and remote-tracking branches.
func (r Ref) IsBranch() bool {
	return strings.HasPrefix(r.String(), "refs/heads/") || strings.HasPrefix(r.String(), "refs/remotes/")
}

// ID follows symbolic refs, returning an empty ID for missing refs and cycles.
func (r RefSnapshot) ID(name string) string {
	for range 5 {
		value := r[name]
		next, ok := strings.CutPrefix(value, "ref: ")
		if !ok {
			return value
		}
		name = next
	}
	return ""
}

// Resolve tries the exact name before short names in Git precedence order.
// For a symbolic ref, it returns the immediate target and the final object ID.
func (r RefSnapshot) Resolve(name string) (Ref, string) {
	for _, before := range []string{"", "refs/", "refs/tags/", "refs/heads/", "refs/remotes/"} {
		if id := r.ID(before + name); id != "" {
			ref := before + name
			if to, ok := strings.CutPrefix(r[ref], "ref: "); ok {
				ref = to
			}
			return Ref(ref), id
		}
	}
	return "", ""
}

// List formats matching refs in name order, as for-each-ref does for the cache.
func (r RefSnapshot) List(under ...string) string {
	prefixes := make([]string, len(under))
	for i, prefix := range under {
		prefixes[i] = strings.TrimSuffix(prefix, "/")
	}
	var names []string
	size := 0
	for name, value := range r {
		for _, prefix := range prefixes {
			rest, ok := strings.CutPrefix(name, prefix)
			if ok && (rest == "" || strings.HasPrefix(rest, "/")) {
				names = append(names, name)
				size += len(value) + len(name) + 2
				break
			}
		}
	}
	slices.Sort(names)
	var lines strings.Builder
	lines.Grow(size)
	for _, name := range names {
		if id := r.ID(name); id != "" {
			lines.WriteString(id)
			lines.WriteByte(' ')
			lines.WriteString(name)
			lines.WriteByte('\n')
		}
	}
	return lines.String()
}
