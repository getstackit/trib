package engine

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Match only the exact log requests we can answer. The answer cache
// checks plainHistory for these formats, even on a hit.
func localLogFormat(args []string) bool {
	if len(args) >= 5 && len(args) <= 4+shortWalk && args[0] == "--topo-order" {
		return args[1] == "--boundary" && args[2] == workFormat && strings.HasPrefix(args[3], "^")
	}
	switch len(args) {
	case 3:
		return args[1] == pastFormat && slices.Equal(args, recent(args[2])[1:]) || args[0] == "-1" && args[1] == "--format=%B" ||
			args[0] == "--first-parent" && args[1] == "--format=%s"
	case 4:
		return args[0] == "-z" && args[1] == "--format=%H %P%n%B" && strings.HasPrefix(args[2], "^")
	case 6:
		return args[0] == "--first-parent" && strings.HasPrefix(args[1], "--skip=") &&
			strings.HasPrefix(args[2], "--max-count=") && args[3] == "-z" && args[4] == historyFormat
	}
	return false
}

func (r Repo) localLog(args []string) (string, bool) {
	if !localLogFormat(args) {
		return "", false
	}
	id := args[len(args)-1]
	// Lost-work and evidence checks ask about the tracking ref directly.
	// Resolve it just as the answer cache does, including a caller's snapshot.
	if id == "HEAD" || strings.HasPrefix(id, "refs/") {
		_, id = r.resolve(id)
	}
	if !isID(id) {
		return "", false
	}
	switch args[0] {
	case "-1":
		c, ok := r.localCommit(id)
		return strings.TrimRight(c.message, "\n"), ok
	case "--first-parent":
		if len(args) == 6 {
			return r.shortHistory(id, args[1], args[2])
		}
		return r.passSubjects(id)
	case "--topo-order", "-z":
		work := args[0] == "--topo-order"
		exclude := 2
		if work {
			exclude = 3
		}
		base := args[exclude][1:]
		if strings.HasPrefix(base, "refs/") {
			_, base = r.resolve(base)
		}
		tips := args[exclude+1:]
		if len(tips) > 1 {
			return r.stackLog(base, tips)
		}
		return r.linearLog(base, id, work)
	default:
		return r.recentObjects(id)
	}
}

// Pass records contain just the displaced tag's commit ID. Extend the
// last answer as a stage advances, without revisiting every older pass.
func (r Repo) passSubjects(id string) (string, bool) {
	var subjects []string
	for range shortWalk {
		c, ok := r.localCommit(id)
		subject := strings.TrimSuffix(c.message, "\n")
		if !ok || !isID(subject) || len(c.parents) > 1 {
			return "", false
		}
		subjects = append(subjects, subject)
		if len(c.parents) == 0 {
			return strings.Join(subjects, "\n"), true
		}
		id = c.parents[0]
		if tail, hit := r.recall([]string{"log", "--first-parent", "--format=%s", id}); hit {
			return strings.Join(append(subjects, tail), "\n"), true
		}
	}
	return "", false
}

// stackLog handles several short branches built on the same target.
// Read shared parents once. With no merges, --topo-order starts with
// the newest tip (argument order for ties), then follows its parents
// until a parent still has another child. Emit the target once, last.
func (r Repo) stackLog(base string, tips []string) (string, bool) {
	if !isID(base) {
		return "", false
	}
	commits := make(map[string]localCommit)
	children := make(map[string]int)
	var starts []string
	for _, tip := range tips {
		if !isID(tip) {
			return "", false
		}
		for id := tip; id != base; {
			if _, seen := commits[id]; seen {
				break
			}
			if len(commits) >= shortWalk-1 {
				return "", false
			}
			c, ok := r.localCommit(id)
			if !ok || len(c.parents) != 1 {
				return "", false
			}
			if id == tip {
				starts = append(starts, id)
			}
			commits[id] = c
			id = c.parents[0]
			children[id]++
		}
	}
	if len(commits) == 0 {
		return "", false
	}
	// A tip listed before its descendant was added to starts too.
	starts = slices.DeleteFunc(starts, func(id string) bool { return children[id] != 0 })
	slices.SortStableFunc(starts, func(a, b string) int { return commits[b].committed.Compare(commits[a].committed) })
	var out strings.Builder
	for _, tip := range starts {
		for id := tip; id != base && children[id] == 0; {
			c := commits[id]
			if !c.writeWork(&out, ">") {
				return "", false
			}
			id = c.parents[0]
			children[id]--
		}
	}
	c, ok := r.localCommit(base)
	if !ok || !c.writeWork(&out, "-") {
		return "", false
	}
	return strings.TrimSuffix(out.String(), "\n"), true
}

// A branch built directly on the target has only one possible ordering.
// Require the exact base. Leave divergent branches, merges and longer
// ranges to Git.
func (r Repo) linearLog(base, id string, work bool) (string, bool) {
	if !isID(base) {
		return "", false
	}
	var out strings.Builder
	for range shortWalk {
		c, ok := r.localCommit(id)
		if !ok {
			return "", false
		}
		if work && (id != base || out.Len() != 0) {
			mark := ">"
			if id == base {
				mark = "-"
			}
			if !c.writeWork(&out, mark) {
				return "", false
			}
		}
		if id == base {
			return strings.TrimSuffix(out.String(), "\n"), true
		}
		if len(c.parents) != 1 {
			return "", false
		}
		id = c.parents[0]
		if !work {
			out.WriteString(c.id + " " + id + "\n" + c.message + "\x00")
		}
	}
	return "", false
}

// Keep the workFormat fields in lockstep. Let Git interpret possible
// trailers, continuation lines and multi-line subjects.
func (c localCommit) writeWork(out *strings.Builder, mark string) bool {
	title, body, _ := strings.Cut(strings.TrimSuffix(c.message, "\n"), "\n\n")
	if title == "" || strings.TrimSpace(title) != title || strings.Contains(title, "\n") {
		return false
	}
	if body != "" || strings.Contains(title, ":") {
		lower := strings.ToLower(c.message)
		for _, key := range []string{startTrailer, dropTrailer, hotfixForTrailer, agentTrailer, personTrailer} {
			if strings.Contains(lower, strings.ToLower(key)) {
				return false
			}
		}
	}
	fields := []string{mark, c.id, strings.Join(c.parents, " "), c.tree, c.authored.Format(time.RFC3339),
		"", "", "", "", "", c.committed.Format(time.RFC3339), c.author, c.email, title}
	out.WriteString(strings.Join(fields, "\x00"))
	out.WriteByte('\n')
	return true
}

// For short first-parent histories of plain one-line commits there is
// no body or trailer interpretation to do. Leave other messages to Git.
func (r Repo) shortHistory(id, offset, limit string) (string, bool) {
	skip, err := strconv.Atoi(strings.TrimPrefix(offset, "--skip="))
	if err != nil || skip < 0 || skip >= shortWalk {
		return "", false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(limit, "--max-count="))
	if err != nil || n <= 0 {
		return "", false
	}
	var out strings.Builder
	for i := range shortWalk {
		c, ok := r.localCommit(id)
		if !ok {
			return "", false
		}
		if i >= skip {
			title := strings.TrimSuffix(c.message, "\n")
			if title == "" || strings.TrimSpace(title) != title || strings.ContainsAny(title, "\n:") {
				return "", false
			}
			fields := []string{id, strings.Join(c.parents, " "), c.author, c.committed.Format(time.RFC3339),
				"", "", "", "", "", title, ""}
			out.WriteString(strings.Join(fields, "\n"))
			out.WriteByte(0)
			n--
		}
		if n == 0 || len(c.parents) == 0 {
			return out.String(), true
		}
		id = c.parents[0]
	}
	return "", false
}
