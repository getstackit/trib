package doc

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The README grew to 4,000 lines before its guides moved to doc/src.
func TestReadmeStaysShort(t *testing.T) {
	text, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(text), "\n"); lines > 150 {
		t.Errorf("README.md has %d lines, and should have at most 150. Describe features on a page in doc/src and link to it", lines)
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
