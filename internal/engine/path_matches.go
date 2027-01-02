package engine

import (
	"context"
	"slices"
	"strings"
)

const maxPathMatchBytes = 4 << 20

// Git's glob pathspecs depend on names and modes. Trees containing different
// versions of the same paths can reuse which rows matched, never their IDs.
type pathMatches struct {
	queue    *Queue
	staged   map[string]string
	listings map[string]map[string][]bool
	bytes    int
}

func (m *pathMatches) reserve(n int) bool {
	if m.bytes+n > maxPathMatchBytes {
		return false
	}
	m.bytes += n
	return true
}

func (m *pathMatches) forListing(all []string, width int) map[string][]bool {
	if len(all) > maxPathMatchBytes/8 {
		return nil
	}
	// Each row loses " <id> 0" and gains a NUL separator. Size the key
	// before copying the paths, even when another tree already has it.
	size := 0
	for _, entry := range all {
		size += len(entry) - width - 2
	}
	if size <= 0 || size > maxPathMatchBytes {
		return nil
	}
	var names strings.Builder
	names.Grow(size)
	for _, entry := range all {
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok || name == "" {
			return nil
		}
		mode, rest, _ := strings.Cut(meta, " ")
		id, stage, _ := strings.Cut(rest, " ")
		if len(id) != width || stage != "0" {
			return nil
		}
		names.WriteString(mode)
		names.WriteByte('\t')
		names.WriteString(name)
		names.WriteByte(0)
	}
	key := names.String()
	if saved := m.listings[key]; saved != nil {
		return saved
	}
	if !m.reserve(names.Cap() + 64) {
		return nil
	}
	if m.listings == nil {
		m.listings = make(map[string]map[string][]bool)
	}
	saved := make(map[string][]bool)
	m.listings[key] = saved
	return saved
}

// Wait for a real miss. A warm snapshot needs no listings, and when one
// branch moves the other trees usually have this selection cached already.
func (m *pathMatches) prepare(r Repo, tree string, patterns, always []string, known map[string]input) {
	q := m.queue
	m.queue = nil
	if q == nil || q.unlanded == nil || len(q.Branches)+len(q.Requests) < 2 || !r.plainHistory() {
		return
	}
	trees := []string{tree}
	add := func(sha string) {
		id := q.unlanded.commits[sha].tree
		if id == "" || len(trees) >= 64 || slices.Contains(trees, id) {
			return
		}
		var buf [1024]byte
		key := appendSelectionKey(buf[:0], id, patterns, always)
		if _, ok := known[string(key)]; !ok {
			trees = append(trees, id)
		}
	}
	for _, b := range q.Branches {
		add(b.SHA)
	}
	for _, req := range q.Requests {
		add(req.SHA)
	}
	m.staged = r.commands().TreeIndexes(context.Background(), trees)
}
