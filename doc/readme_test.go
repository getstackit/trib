package doc

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The README grew to 36,000 words before its guides moved to doc/src and lost two thirds. Cut
// something before you raise a limit.
func TestDocumentsStayShort(t *testing.T) {
	files, err := filepath.Glob("src/*.md")
	if err != nil {
		t.Fatal(err)
	}
	limits := map[string]int{"../README.md": 600, "../AGENTS.md": 1000, "../CLAUDE.md": 50, "src/monitoring.md": 4000,
		"../ADAPTERS.md": 4000, "../EVENTS.md": 3500, "../skills/trib/SKILL.md": 1000}
	for _, file := range files {
		if limits[file] == 0 {
			limits[file] = 2600
		}
	}
	for file, limit := range limits {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if words := len(strings.Fields(string(text))); words > limit {
			t.Errorf("%s has %d words, and should have at most %d", file, words, limit)
		}
	}
}

var (
	links       = regexp.MustCompile(`\]\(([^):#]*\.md)?(?:#([^)]+))?\)`)
	headings    = regexp.MustCompile(`(?m)^#+ (.+)$`)
	fences      = regexp.MustCompile("(?ms)^ *```.*?^ *```$")
	notInAnchor = regexp.MustCompile(`[^\p{L}\p{N}_ -]`)
)

// The docs site checks links between its own pages. These documents are read on GitHub.
func TestLinksInDocumentsOnGitHub(t *testing.T) {
	files, err := filepath.Glob("../*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range append(files, "README.md") {
		for _, link := range links.FindAllStringSubmatch(withoutCode(t, file), -1) {
			target := file
			if link[1] != "" {
				target = filepath.Join(filepath.Dir(file), link[1])
			}
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s links to %s, which doesn't exist", file, link[1])
				continue
			}
			if link[2] != "" && !slices.Contains(anchors(t, target), link[2]) {
				t.Errorf("%s links to #%s, a heading that %s doesn't have", file, link[2], target)
			}
		}
	}
}

func withoutCode(t *testing.T, file string) string {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return fences.ReplaceAllString(string(text), "")
}

func anchors(t *testing.T, file string) (found []string) {
	t.Helper()
	for _, h := range headings.FindAllStringSubmatch(withoutCode(t, file), -1) {
		plain := notInAnchor.ReplaceAllString(strings.ToLower(h[1]), "")
		found = append(found, strings.ReplaceAll(plain, " ", "-"))
	}
	return found
}
