package doc

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// documents is all that people read about using trib.
func documents(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob("src/*.md")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, adapterPages(t)...)
	return readDocuments(t, append(files, "../ADAPTERS.md"))
}

func readDocuments(t *testing.T, files []string) string {
	t.Helper()
	var all strings.Builder
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(text)
	}
	return all.String()
}

func TestSettingsAreDocumented(t *testing.T) {
	source, err := os.ReadFile("../internal/config/settings.go")
	if err != nil {
		t.Fatal(err)
	}
	text := documents(t)
	found := regexp.MustCompile(`(?m)^\t"([a-z_.-]+)": +(?:true|false),`).FindAllStringSubmatch(string(source), -1)
	if len(found) < 40 {
		t.Fatalf("found only %d settings", len(found))
	}
	for _, m := range found {
		name := m[1][strings.LastIndex(m[1], ".")+1:]
		if !regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `:`).MatchString(text) {
			t.Errorf("no page has an example with %s from trib.yaml", m[1])
		}
	}
}

// notInDocs has variables that nobody has to set.
var notInDocs = []string{
	"TRIB_COMMIT_TREE", "TRIB_ADAPTER_GITHUB_TOKEN_FILE", "TRIB_SECRETS_PROJECT", // between trib's own processes
	"TRIB_DEPOT_REPORT", "TRIB_DEPOT_TOKEN", "TRIB_DEPOT_BLOB_TOKEN", "TRIB_DEPOT_PACK_TOKEN", "TRIB_DEPOT_PREVIOUS_TOKEN", // short-lived worker grant
	"TRIB_VERSION", // the images have it built in
	"TRIB_WITH",    // the worker image sets it
}

// notInImages has variables that deploy/start needn't pass on.
var notInImages = []string{
	"TRIB_AGENT", "TRIB_AGENT_LISTENER", "TRIB_SESSION", "TRIB_PERSON", "TRIB_LOCAL_JOBS", "TRIB_SHADOW", // where people and agents commit
	"TRIB_DEPOT_REPORT", "TRIB_DEPOT_TOKEN", "TRIB_DEPOT_BLOB_TOKEN", "TRIB_DEPOT_PACK_TOKEN", "TRIB_DEPOT_PREVIOUS_TOKEN", "TRIB_BEGAN", "TRIB_SLOT", "TRIB_GIVES", "TRIB_COMMIT_TREE", // trib sets these itself
	"TRIB_ADAPTER_LOGIN_",            // a prefix, see the others
	"TRIB_ADAPTER_LOCAL_WORKER",      // for one machine without images
	"TRIB_ADAPTER_GITHUB_TOKEN_FILE", // trib sets it for a project's watcher
	"TRIB_SECRETS_PROJECT",           // trib sets it as well
	"TRIB_TIMINGS",                   // set for checks without secrets
	// Only a machine of your own can read these files, see "Limit access on a machine".
	"TRIB_SECRETS_FILE", "TRIB_PROVIDER_GITHUB_APP_ID", "TRIB_PROVIDER_GITHUB_KEY_FILE",
}

// A variable that the images don't pass on does nothing, and says nothing.
func TestVariablesAreDocumentedAndPassedOn(t *testing.T) {
	named := regexp.MustCompile(`"(TRIB_[A-Z_0-9]*[A-Z0-9])"|\b(Private|Login|Provider)Prefix ?\+ ?"([A-Z_]+)"`)
	prefixes := map[string]string{"Private": "TRIB_ADAPTER_", "Login": "TRIB_ADAPTER_LOGIN_", "Provider": "TRIB_PROVIDER_"}
	variables := map[string]string{}
	for _, dir := range []string{"../internal", "../adapters", "../adapter"} {
		err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
				return err
			}
			source, err := os.ReadFile(file)
			for _, m := range named.FindAllStringSubmatch(string(source), -1) {
				variables[m[1]+prefixes[m[2]]+m[3]] = file
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	start, err := os.ReadFile("../deploy/start")
	if err != nil {
		t.Fatal(err)
	}
	if len(variables) < 30 {
		t.Fatalf("found only %d variables", len(variables))
	}
	text := documents(t)
	for _, name := range slices.Sorted(maps.Keys(variables)) {
		whole := regexp.MustCompile(`\b` + name + `\b`)
		if !whole.MatchString(text) && !slices.Contains(notInDocs, name) {
			t.Errorf("no page has %s from %s", name, variables[name])
		}
		if !whole.Match(start) && !slices.Contains(notInImages, name) {
			t.Errorf("deploy/start doesn't pass on %s from %s", name, variables[name])
		}
	}
}
