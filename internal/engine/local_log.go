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
		if len(tips) == 1 {
			tips = []string{id}
		}
		return r.stackLog(base, tips, work)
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

// Read each commit at most once. When the target has moved, a branch
// can run into an earlier merge or the root instead of the target.
// Stop there only if the target also reaches it. All ancestors below
// that point are excluded, so we need not open them.
func (r Repo) stackCommits(base string, tips []string) (map[string]localCommit, map[string]bool, bool) {
	commits := make(map[string]localCommit)
	read := func(id string) bool {
		if !isID(id) || len(commits) >= shortWalk {
			return false
		}
		c, ok := r.localCommit(id)
		commits[id] = c
		return ok
	}
	if !read(base) {
		return nil, nil, false
	}
	var stop string
	for _, id := range tips {
		for commits[id].id == "" {
			if !read(id) {
				return nil, nil, false
			}
			parents := commits[id].parents
			if len(parents) != 1 {
				if stop != "" && stop != id {
					return nil, nil, false
				}
				stop = id
				break
			}
			id = parents[0]
		}
	}
	excluded := map[string]bool{base: true}
	if stop != "" {
		pending := []string{base}
		for len(pending) > 0 {
			id := pending[0]
			pending = pending[1:]
			for _, parent := range commits[id].parents {
				if excluded[parent] {
					continue
				}
				if commits[parent].id == "" && !read(parent) {
					return nil, nil, false
				}
				excluded[parent] = true
				if parent != stop {
					pending = append(pending, parent)
				}
			}
		}
		if !excluded[stop] {
			return nil, nil, false
		}
	}
	return commits, excluded, true
}

// With no incoming merges, --topo-order starts with the newest tip
// (argument order for ties), then follows its parents until a parent
// still has another child. Leave multiple boundary ordering to Git.
// The raw message format is only requested for a single linear tip.
func (r Repo) stackLog(base string, tips []string, work bool) (string, bool) {
	commits, excluded, ok := r.stackCommits(base, tips)
	if !ok {
		return "", false
	}
	children := make(map[string]int)
	for id, c := range commits {
		if !excluded[id] {
			children[c.parents[0]]++
		}
	}
	var starts []string
	for _, id := range tips {
		if !excluded[id] && children[id] == 0 && !slices.Contains(starts, id) {
			starts = append(starts, id)
		}
	}
	slices.SortStableFunc(starts, func(a, b string) int { return commits[b].committed.Compare(commits[a].committed) })
	var out strings.Builder
	var boundary string
	for _, tip := range starts {
		for id := tip; children[id] == 0; {
			c := commits[id]
			parent := c.parents[0]
			if !work {
				out.WriteString(c.id + " " + parent + "\n" + c.message + "\x00")
			} else if !c.writeWork(&out, ">") {
				return "", false
			}
			if excluded[parent] {
				if boundary != "" && boundary != parent {
					return "", false
				}
				boundary = parent
				break
			}
			id = parent
			children[id]--
		}
	}
	if work && boundary != "" && !commits[boundary].writeWork(&out, "-") {
		return "", false
	}
	return strings.TrimSuffix(out.String(), "\n"), true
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
