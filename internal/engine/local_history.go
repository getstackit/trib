package engine

import (
	"os"
	"strings"
	"time"
)

// A landing made by makeLanding has a single line subject, a title for
// older clients and a final paragraph of TRIB trailers. Only handle this
// simple grammar. Let Git interpret continuations, duplicates and prose.
func landingFields(body string) (map[string]string, bool) {
	block, ok := strings.CutSuffix(body, "\n")
	if !ok {
		return nil, false
	}
	if title, rest, found := strings.Cut(block, "\n\n"); found {
		if title == "" || strings.Contains(title, "\n") || strings.HasPrefix(title, "---") {
			return nil, false
		}
		block = rest
	}
	values := make(map[string]string)
	for line := range strings.SplitSeq(block, "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if !ok || !strings.HasPrefix(key, "Trib-") || value == "" || strings.TrimSpace(value) != value {
			return nil, false
		}
		for _, c := range key {
			if c != '-' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
				return nil, false
			}
		}
		for _, field := range []string{landedTrailer, quarantineTrailer, backTrailer, revertTrailer, hotfixTrailer} {
			if strings.EqualFold(field, key) {
				if values[field] != "" {
					return nil, false
				}
				values[field] = value
				break
			}
		}
	}
	return values, strings.Contains(values[landedTrailer], " request=")
}

// Check effective settings once per repo config. In isolated environments
// with explicit config files, we can rule out overrides without starting Git.
func (r Repo) standardTrailers() bool {
	if os.Getenv("GIT_CONFIG") != "" {
		return false
	}
	if os.Getenv("GIT_CONFIG_NOSYSTEM") == "1" && os.Getenv("GIT_CONFIG_GLOBAL") != "" &&
		os.Getenv("GIT_CONFIG_COUNT") == "" && os.Getenv("GIT_CONFIG_PARAMETERS") == "" {
		path := os.Getenv("GIT_CONFIG_GLOBAL")
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
			return false
		}
		global, err := os.ReadFile(path)
		local, ok := r.shared("config")
		if err != nil || !ok {
			return false
		}
		settings := strings.ToLower(string(global) + "\n" + local)
		for _, key := range []string{"include", "worktreeconfig", "trailer", "comment", "encoding"} {
			if strings.Contains(settings, key) {
				return false
			}
		}
		return true
	}
	names, err := r.git("config", "--list", "--name-only")
	if err != nil {
		return false
	}
	for key := range strings.Lines(names) {
		if strings.HasPrefix(key, "trailer.") || strings.HasPrefix(key, "core.comment") || strings.HasPrefix(key, "i18n.") {
			return false
		}
	}
	return true
}

func (r Repo) firstParents(id string, skip, n int, cleanup bool) (string, bool) {
	var out strings.Builder
	var hasTrailers bool
	for i := range shortWalk {
		c, ok := r.localCommit(id)
		if !ok {
			return "", false
		}
		if i >= skip {
			title, body, _ := strings.Cut(c.message, "\n\n")
			title = strings.TrimSuffix(title, "\n")
			if title == "" || strings.TrimSpace(title) != title || strings.Contains(title, "\n") || strings.HasPrefix(title, "---") {
				return "", false
			}
			var values map[string]string
			if body != "" {
				values, ok = landingFields(body)
				if !ok {
					return "", false
				}
				hasTrailers = true
			}
			when := c.committed.Format(time.RFC3339)
			if cleanup {
				out.WriteString(id + " " + when + " " + values[landedTrailer] + "\n")
			} else {
				fields := []string{id, strings.Join(c.parents, " "), c.author, when,
					values[landedTrailer], values[quarantineTrailer], values[backTrailer],
					values[revertTrailer], values[hotfixTrailer], title, body}
				out.WriteString(strings.Join(fields, "\n"))
				out.WriteByte(0)
			}
			n--
		}
		if n == 0 || len(c.parents) == 0 {
			if hasTrailers && !r.standardTrailers() {
				return "", false
			}
			return strings.TrimSuffix(out.String(), "\n"), true
		}
		id = c.parents[0]
	}
	return "", false
}
