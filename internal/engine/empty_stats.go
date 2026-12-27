package engine

import (
	"bytes"
	"strings"

	"github.com/go-git/go-git/v6/plumbing"
	format "github.com/go-git/go-git/v6/plumbing/format/config"

	"github.com/getstackit/trib/internal/git"
)

// Fixture queues often add empty files or announcements. Only the
// paths matter for those extents. Require every old entry verbatim, so
// renames, deletions and edits always go to Git together. The caller
// has checked plainHistory and needs no ordering across commits.
func (r Repo) emptyStats(ids []string) (string, bool) {
	if len(ids) == 0 || len(ids) > shortWalk {
		return "", false
	}
	f := format.SHA1
	if len(ids[0]) == 64 {
		f = format.SHA256
	}
	empty := plumbing.NewHasher(f, plumbing.BlobObject, 0).Sum()
	var out strings.Builder
	var added bool
	for _, id := range ids {
		c, ok := r.localCommit(id)
		if !ok || len(c.parents) != 1 || strings.Contains(strings.ToLower(c.message), strings.ToLower(trailerName)) {
			return "", false
		}
		base, _, ok := r.looseLinks(c.parents[0])
		if !ok {
			return "", false
		}
		out.WriteString("\x01" + id + "\x02\x02\x00")
		if c.tree == base {
			continue
		}
		kind, old, ok := r.object(base)
		if !ok || kind != "tree" {
			return "", false
		}
		kind, next, ok := r.object(c.tree)
		if !ok || kind != "tree" || len(next) > 32<<10 || len(next) <= len(old) {
			return "", false
		}
		out.WriteByte('\n')
		for len(next) > 0 {
			mode, name, raw, rest, ok := git.NextTreeEntry(next, len(id))
			if !ok {
				return "", false
			}
			entry := next[:len(next)-len(rest)]
			next = rest
			if tail, same := bytes.CutPrefix(old, entry); same {
				old = tail
				continue
			}
			if mode != "100644" || !bytes.Equal(raw, empty.Bytes()) || strings.ContainsAny(name, "\x01\x02") {
				return "", false
			}
			out.WriteString("0\t0\t" + name + "\x00")
			added = true
		}
		if len(old) != 0 {
			return "", false
		}
	}
	if added {
		if kind, data, ok := r.object(empty.String()); !ok || kind != "blob" || len(data) != 0 {
			return "", false
		}
	}
	return out.String(), true
}
