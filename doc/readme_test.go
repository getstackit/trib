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
	subpages, err := filepath.Glob("src/*/*.md")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, subpages...)
	limits := map[string]int{"../README.md": 600, "../AGENTS.md": 500, "../CLAUDE.md": 50, "src/monitoring.md": 4000,
		"../ADAPTERS.md": 900, "../EVENTS.md": 3500, "../skills/trib/SKILL.md": 900}
	for _, file := range files {
		if limits[file] == 0 {
			limits[file] = 2100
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
	onSite      = regexp.MustCompile(`https://getstackit\.github\.io/trib/([a-z./-]*[a-z/])?(?:#([\w-]+))?`)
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

// Agents in other projects have copies of the skill, and trib's help, with these addresses.
func TestAddressesOfTheDocsSiteWork(t *testing.T) {
	found := 0
	for _, file := range []string{"../skills/trib/SKILL.md", "../internal/cli/cli.go", "../README.md", "../RELEASES.md", "../ADAPTERS.md"} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range onSite.FindAllStringSubmatch(string(text), -1) {
			found++
			if m[1] == "" || m[1] == "llms.txt" {
				continue
			}
			page := "src/" + strings.Trim(strings.TrimSuffix(m[1], "index.md"), "/") + ".md"
			switch page {
			case "src/adapters.md":
				page = "../ADAPTERS.md"
			case "src/events.md":
				page = "../EVENTS.md"
			}
			if _, err := os.Stat(page); err != nil {
				t.Errorf("%s has the address %s, which the site lacks. Older copies have it too, so keep that page", file, m[0])
			} else if m[2] != "" && !slices.Contains(anchors(t, page), m[2]) {
				t.Errorf("%s has the address %s, and %s has no such heading. Older copies have it too, so keep the heading", file, m[0], page)
			}
		}
	}
	if found == 0 {
		t.Fatal("found no addresses")
	}
}

// Whoever reads these has the pages beside them, at the same version.
func TestAgentsHereReadTheFiles(t *testing.T) {
	for _, file := range []string{"../AGENTS.md", "../CLAUDE.md"} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if address := onSite.FindString(string(text)); address != "" {
			t.Errorf("%s has the address %s. Link to the file in doc/src", file, address)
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
