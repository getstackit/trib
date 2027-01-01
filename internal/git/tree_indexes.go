package git

import (
	"context"
	"io"
	"strings"
)

// A queue can contain many copies of a large tree. Stop the speculative
// read at the limit and let the caller fetch individual listings instead.
const maxIndexOutput = 8 << 20

type indexOutput struct {
	data strings.Builder
}

func (out *indexOutput) Write(p []byte) (int, error) {
	if len(p) > maxIndexOutput-out.data.Len() {
		return 0, io.ErrShortWrite
	}
	// Grow doubles capacity when the next pipe read would overflow it.
	out.data.Grow(len(p))
	return out.data.Write(p)
}

// TreeIndexes lists several trees with a single process. Diffing from the
// empty tree gives one addition per path, including modes and object IDs.
// Only return listings that reproduce the requested tree exactly.
func (r Repository) TreeIndexes(ctx context.Context, trees []string) map[string]string {
	if len(trees) < 2 || len(trees) > 64 {
		return nil
	}
	width := len(trees[0])
	empty, ok := IndexTreeID("", width)
	if !ok {
		return nil
	}
	var input strings.Builder
	for _, tree := range trees {
		if !IsID(tree) || len(tree) != width {
			return nil
		}
		input.WriteString(empty + " " + tree + "\n")
	}
	var out indexOutput
	err := r.runTo(ctx, nil, input.String(), &out, "diff-tree", "-r", "--raw", "--no-renames", "--no-abbrev", "--ignore-submodules=none", "-z", "--stdin")
	if err != nil {
		return nil
	}
	return parseTreeIndexes(out.data.String(), empty, trees)
}

func parseTreeIndexes(out, empty string, trees []string) map[string]string {
	result := make(map[string]string, len(trees))
	// Index rows omit the old mode, old ID and status. All of them
	// together fit in less space than the raw diff.
	var rows strings.Builder
	rows.Grow(len(out))
	for _, tree := range trees {
		var ok bool
		out, ok = strings.CutPrefix(out, empty+" "+tree+"\n")
		if !ok {
			return nil
		}
		start := rows.Len()
		for strings.HasPrefix(out, ":") {
			header, rest, ok := strings.Cut(out, "\x00")
			if !ok {
				return nil
			}
			name, rest, ok := strings.Cut(rest, "\x00")
			if !ok || name == "" {
				return nil
			}
			out = rest
			// :000000 mode zero-id object-id A NUL path NUL
			meta, ok := strings.CutPrefix(header, ":000000 ")
			mode, ids, _ := strings.Cut(meta, " ")
			_, tail, _ := strings.Cut(ids, " ")
			id, status, _ := strings.Cut(tail, " ")
			if !ok || status != "A" || len(id) != len(tree) {
				return nil
			}
			rows.WriteString(mode)
			rows.WriteByte(' ')
			rows.WriteString(id)
			rows.WriteString(" 0\t")
			rows.WriteString(name)
			rows.WriteByte(0)
		}
		entries := rows.String()[start:]
		if id, ok := IndexTreeID(entries, len(tree)); !ok || id != tree {
			return nil
		}
		result[tree] = entries
	}
	if out != "" {
		return nil
	}
	return result
}
