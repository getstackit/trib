package engine

import "strings"

const maxPathMatchBytes = 4 << 20

// Git's glob pathspecs depend on names and modes. Trees containing different
// versions of the same paths can reuse which rows matched, never their IDs.
type pathMatches struct {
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
	var names strings.Builder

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
		if names.Len() > maxPathMatchBytes {
			return nil
		}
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
