package doc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
)

// contract has what trib sends for each question, and what it takes for an answer.
var contract = map[string][2]any{
	"stacks":    {&adapter.StacksRequest{}, &adapter.StacksAnswer{}},
	"prepare":   {&adapter.PrepareRequest{}, &adapter.StackPlan{}},
	"finish":    {&adapter.FinishRequest{}, &adapter.FinishAnswer{}},
	"pulls":     {&adapter.PullsRequest{}, &adapter.PullsAnswer{}},
	"news":      {&adapter.NewsRequest{}, &adapter.NewsAnswer{}},
	"status":    {&adapter.StatusRequest{}, &adapter.StatusAnswer{}},
	"obstacles": {&adapter.ObstaclesRequest{}, &adapter.ObstaclesAnswer{}},
	"merge":     {&adapter.MergeRequest{}, &adapter.MergeAnswer{}},
	"update":    {&adapter.UpdateRequest{}, &adapter.UpdateAnswer{}},
	"deploy":    {&adapter.DeployRequest{}, &adapter.DeployAnswer{}},
	"running":   {&adapter.RunningRequest{}, &adapter.RunningAnswer{}},
	"promotion": {&adapter.PromotionRequest{}, &adapter.PromotionAnswer{}},
	"workers":   {&adapter.WorkersRequest{}, &adapter.WorkersAnswer{}},
	"exec":      {&adapter.ExecRequest{}, &adapter.ExecAnswer{}},
	"plan":      {&adapter.PackRequest{}, &adapter.PackAnswer{}},
	"graph":     {&adapter.GraphRequest{}, &adapter.GraphAnswer{}},
	"fix":       {&adapter.FixRequest{}, &adapter.FixAnswer{}},
	"secret":    {&adapter.SecretRequest{}, &adapter.SecretAnswer{}},
}

func adapterPages(t *testing.T) []string {
	t.Helper()
	pages, err := filepath.Glob("src/adapters/*.md")
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func TestAdapterGuidesLinked(t *testing.T) {
	index := withoutCode(t, "../ADAPTERS.md")
	for _, page := range adapterPages(t) {
		if !strings.Contains(index, "](doc/"+filepath.ToSlash(page)+")") {
			t.Errorf("link to %s from ADAPTERS.md", page)
		}
	}
}

// A block with no "ask" answers the preceding question on the same page.
func TestAdapterExamplesFitTheContract(t *testing.T) {
	var page, last string
	found := 0
	for _, e := range examples(t) {
		file, _, _ := strings.Cut(e.file, ":")
		if file != "ADAPTERS.md" && !strings.HasPrefix(file, "src/adapters/") {
			continue
		}
		if file != page {
			page, last = file, ""
		}
		if e.language != "json" || strings.HasPrefix(e.before, untested) {
			continue
		}
		found++
		var about struct{ Ask, Event string }
		if err := json.Unmarshal([]byte(e.text), &about); err != nil {
			continue // TestExamplesInDocuments says it
		}
		side := 1
		if ask := about.Ask + about.Event; ask != "" {
			last, side = ask, 0
		} else if last == "" {
			t.Errorf("%s: show the request before its answer", e.file)
			continue
		}
		types, ok := contract[last]
		if !ok {
			t.Errorf("%s: add %q to the contract in this test", e.file, last)
			continue
		}
		in := json.NewDecoder(strings.NewReader(e.text))
		in.DisallowUnknownFields()
		if err := in.Decode(types[side]); err != nil {
			t.Errorf("%s: this doesn't fit the types in adapter/ for %q: %v", e.file, last, err)
		}
	}
	if found == 0 {
		t.Fatal("found no examples")
	}
}

var asked = regexp.MustCompile(`(?:\bon\(|os\.Stdout, )"([a-z-]+)"`)

// Whoever writes an adapter has to find each question that trib can ask.
func TestQuestionsToAdaptersAreDocumented(t *testing.T) {
	text := readDocuments(t, append(adapterPages(t), "../ADAPTERS.md"))
	files, err := filepath.Glob("../adapter/*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, file := range files {
		code, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range asked.FindAllStringSubmatch(string(code), -1) {
			found++
			if !regexp.MustCompile(`"ask": ?"` + m[1] + `"|\| .` + m[1] + `. \|`).MatchString(text) {
				t.Errorf("adapter guides lack the question %q from %s", m[1], filepath.Base(file))
			}
		}
	}
	if found == 0 {
		t.Fatal("found no questions")
	}
}
