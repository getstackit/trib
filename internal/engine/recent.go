package engine

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Bound speculative reads. Git walks long or packed histories in one call.
const shortWalk = 16

type localCommit struct {
	id, tree, message        string
	parents                  []string
	author, email, committer string
	authored, committed      time.Time
}

// Only plain UTF-8 commits with standard identities. Encoding headers,
// signatures and other extensions are left to Git.
func (r Repo) localCommit(id string) (localCommit, bool) {
	var c localCommit
	kind, data, ok := r.object(id)
	if !ok || kind != "commit" || len(data) > 64<<10 || !utf8.Valid(data) {
		return c, false
	}
	c.id = id
	c.tree, c.parents, ok = commitLinks(data)
	if !ok || len(c.tree) != len(id) {
		return c, false
	}
	headers, message, ok := strings.Cut(string(data), "\n\n")
	if !ok || strings.ContainsAny(message, "\x00\r") {
		return c, false
	}
	lines := strings.Split(headers, "\n")
	n := 1 + len(c.parents)
	if len(lines) != n+2 {
		return c, false
	}
	c.message = message
	c.author, c.email, c.authored, ok = identity(lines[n], "author ")
	if !ok {
		return c, false
	}
	_, c.committer, c.committed, ok = identity(lines[n+1], "committer ")
	return c, ok
}

func identity(line, prefix string) (name, email string, when time.Time, ok bool) {
	line, ok = strings.CutPrefix(line, prefix)
	if !ok {
		return
	}
	name, rest, _ := strings.Cut(line, " <")
	email, stamp, _ := strings.Cut(rest, "> ")
	seconds, zone, _ := strings.Cut(stamp, " ")
	if name == "" || strings.TrimSpace(name) != name || strings.ContainsAny(name+email, "<>\x00\r") {
		return "", "", time.Time{}, false
	}
	unix, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil || unix < 0 || unix > 253402300799 {
		return "", "", time.Time{}, false
	}
	offset, err := time.Parse("-0700", zone)
	if err != nil || len(zone) != 5 || zone[1:3] > "23" || zone[3:] > "59" {
		return "", "", time.Time{}, false
	}
	_, east := offset.Zone()
	return name, email, time.Unix(unix, 0).In(time.FixedZone("", east)), true
}

// Reproduce recent's log format for small histories. The answer cache
// has checked plainHistory. A single-parent prefix can extend an existing
// result, even when the rest of the repository is packed.
func (r Repo) recentObjects(id string) (string, bool) {
	if !isID(id) {
		return "", false
	}
	first, ok := r.localCommit(id)
	if !ok {
		return "", false
	}
	queue := []localCommit{first}
	seen := map[string]bool{id: true}
	var out strings.Builder
	linear := true
	for n := 1; len(queue) > 0; n++ {
		c := queue[0]
		queue = queue[1:]
		if n > 1 {
			out.WriteByte('\n')
		}
		fmt.Fprintf(&out, "%s\n%s\n%s\n%s\n%s\n%s\x00", c.id, c.tree, strings.Join(c.parents, " "), c.committed.Format(time.RFC3339), c.committer, c.message)
		linear = linear && len(c.parents) == 1
		if linear {
			if tail, hit := r.recall(recent(c.parents[0])); hit {
				out.WriteByte('\n')
				out.WriteString(historyPrefix(tail, mostPast-n))
				return out.String(), true
			}
		}
		for _, parent := range c.parents {
			if seen[parent] {
				continue
			}
			if len(seen) >= shortWalk {
				return "", false
			}
			seen[parent] = true
			p, ok := r.localCommit(parent)
			if !ok {
				return "", false
			}
			// Like git log's default order, visit the newest pending
			// commit first, preserving discovery order for ties.
			i := len(queue)
			queue = append(queue, p)
			for i > 0 && p.committed.After(queue[i-1].committed) {
				queue[i] = queue[i-1]
				i--
			}
			queue[i] = p
		}
	}
	return out.String(), true
}

func historyPrefix(log string, limit int) string {
	rest := log
	for range limit {
		_, tail, found := strings.Cut(rest, "\x00")
		if !found {
			return log
		}
		rest = tail
	}
	return log[:len(log)-len(rest)]
}
