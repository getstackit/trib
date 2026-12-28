package doc

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/getstackit/trib/internal/config"
)

// A block with this in the line before it isn't tested, and the comment says what it is.
const untested = "<!-- not tested: "

type example struct{ file, language, text, before string }

// examples returns the blocks of code in all documents that people read.
func examples(t *testing.T) (found []example) {
	t.Helper()
	files, err := filepath.Glob("../*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"src", "../skills"} {
		if err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(file, ".md") {
				files = append(files, file)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var now *example
		indent, last := "", ""
		for i, line := range strings.Split(string(data), "\n") {
			rest := strings.TrimLeft(line, " ")
			switch {
			case now == nil && strings.HasPrefix(rest, "```"):
				indent = line[:len(line)-len(rest)]
				language, _, _ := strings.Cut(strings.TrimPrefix(rest, "```"), " ")
				now = &example{file: fmt.Sprintf("%s:%d", strings.TrimPrefix(filepath.ToSlash(file), "../"), i+1), language: language, before: last}
			case now != nil && rest == "```":
				found = append(found, *now)
				now = nil
			case now != nil:
				now.text += strings.TrimPrefix(line, indent) + "\n"
			case rest != "":
				last = rest
				for _, m := range inline.FindAllStringSubmatch(line, -1) {
					found = append(found, example{file: fmt.Sprintf("%s:%d", strings.TrimPrefix(filepath.ToSlash(file), "../"), i+1), text: m[1]})
				}
			}
		}
		if now != nil {
			t.Errorf("%s: this block never ends", now.file)
		}
	}
	return found
}

// What people copy from the documents has to work with the trib that comes with them.
func TestExamplesInDocuments(t *testing.T) {
	commands := declaredFlags(t)
	for _, e := range examples(t) {
		if strings.HasPrefix(e.before, untested) {
			continue
		}
		var err error
		switch e.language {
		case "yaml":
			err = parses(e.text)
		case "json":
			err = json.Unmarshal([]byte(e.text), new(any))
		case "jsonl":
			for line := range strings.Lines(e.text) {
				if err == nil && strings.TrimSpace(line) != "" {
					err = json.Unmarshal([]byte(line), new(any))
				}
			}
		case "sh":
			cmd := exec.Command("bash", "-n")
			cmd.Stdin = strings.NewReader(e.text)
			if out, failed := cmd.CombinedOutput(); failed != nil {
				err = fmt.Errorf("%w: %s", failed, out)
			}
		}
		if err != nil {
			t.Errorf("%s: this %s doesn't work: %v\nMend it, or put “%swhat it is -->” above it if it isn't meant to", e.file, e.language, err, untested)
		}
		if e.language == "sh" || e.language == "" || e.language == "console" {
			for _, wrong := range unknownFlags(commands, e.text) {
				t.Errorf("%s: %s", e.file, wrong)
			}
		}
	}
}

// parses reads a trib.yaml. An example often has only a part of one, so this adds the checks, the
// steps and the first stage that it needs.
func parses(text string) error {
	switch {
	case strings.HasPrefix(strings.TrimSpace(text), "- name: "):
		text = "stages:\n" + text
	case strings.HasPrefix(text, "    "): // what one stage says
		text = "stages:\n  - name: production\n    environment: https://example.com\n    checks: [any]\n" + text
	}
	var file map[string]any
	if err := yaml.Unmarshal([]byte(text), &file); err != nil {
		return err
	}
	checks, _ := file["checks"].(map[string]any)
	if checks == nil {
		checks = map[string]any{}
	}
	stages, _ := file["stages"].([]any)
	steps, _ := file["steps"].(map[string]any)
	if steps == nil {
		steps = map[string]any{}
	}
	var first map[string]any
	if len(stages) > 0 {
		first, _ = stages[0].(map[string]any)
	}
	if first == nil || first["environment"] != nil {
		stages = append([]any{map[string]any{"name": "fast", "checks": []any{"any"}}}, stages...)
		if _, ok := checks["any"]; !ok {
			checks["any"] = "true"
		}
	}
	for _, s := range stages {
		stage, _ := s.(map[string]any)
		of, _ := stage["checks"].([]any)
		if hotfix, ok := stage["hotfix"].(map[string]any); ok {
			more, _ := hotfix["checks"].([]any)
			of = append(slices.Clone(of), more...)
		}
		for _, c := range of {
			needed := map[string]any{}
			switch c := c.(type) {
			case string:
				needed[c] = "true"
			case map[string]any:
				for name, parameters := range c {
					needed[name] = map[string]any{"run": "true", "with": parameters}
				}
			}
			for name, check := range needed {
				if checks[name] == nil && !isStage(stages, name) {
					checks[name] = check
				}
			}
		}
	}
	for _, c := range checks {
		check, _ := c.(map[string]any)
		of, _ := check["needs"].([]any)
		for _, s := range of {
			if name, ok := s.(string); ok && steps[name] == nil {
				steps[name] = map[string]any{"run": "true"}
			}
		}
	}
	file["checks"], file["stages"] = checks, stages
	if len(steps) > 0 {
		file["steps"] = steps
	}
	whole, err := yaml.Marshal(file)
	if err != nil {
		return err
	}
	_, err = config.Parse(whole)
	return err
}

func isStage(stages []any, name string) bool {
	return slices.ContainsFunc(stages, func(s any) bool {
		stage, _ := s.(map[string]any)
		return stage["name"] == name
	})
}

var (
	inline   = regexp.MustCompile("`((?:script/)?trib [^`]+)`")
	command  = regexp.MustCompile(`^\t\{"([a-z-]+)", ` + "`")
	declared = regexp.MustCompile(`\.(?:Bool|String|Int|Int64|Float64|Duration|Func|)(?:Var)?\((?:&?[\w.]+, )?"([a-z][a-z-]*)"`)
	used     = regexp.MustCompile(`(?:^|[\s(])trib ([a-z][a-z-]+)((?: [^|&;>#\n]*)?)`)
	flagHere = regexp.MustCompile(`(?:^| )--?([a-z][a-z-]*)`)
)

// declaredFlags returns the commands of trib, and all flags that any of them has.
func declaredFlags(t *testing.T) (found map[string][]string) {
	t.Helper()
	files, err := filepath.Glob("../internal/cli/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("found no commands: %v", err)
	}
	found = map[string][]string{"help": nil}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(file) == "cli.go" {
			for line := range strings.Lines(string(data)) {
				if m := command.FindStringSubmatch(line); m != nil {
					found[m[1]] = nil
				}
			}
		}
		for _, m := range declared.FindAllStringSubmatch(string(data), -1) {
			found[""] = append(found[""], m[1])
		}
	}
	return found
}

// unknownFlags finds commands and flags of trib that don't exist.
func unknownFlags(commands map[string][]string, text string) (wrong []string) {
	text = strings.ReplaceAll(text, "\\\n", " ")
	for line := range strings.Lines(text) {
		line = strings.TrimPrefix(strings.TrimSpace(line), "$ ")
		if !strings.HasPrefix(line, "trib ") && !strings.HasPrefix(line, "script/trib ") {
			continue
		}
		m := used.FindStringSubmatch(strings.TrimPrefix(" "+line, " script/"))
		if m == nil {
			continue
		}
		if _, ok := commands[m[1]]; !ok {
			wrong = append(wrong, "trib has no command "+m[1])
			continue
		}
		bare := regexp.MustCompile(`"[^"]*"|'[^']*'`).ReplaceAllString(m[2], "")
		for _, flag := range flagHere.FindAllStringSubmatch(bare, -1) {
			if !slices.Contains(commands[""], flag[1]) {
				wrong = append(wrong, fmt.Sprintf("trib %s has no flag -%s", m[1], flag[1]))
			}
		}
	}
	return wrong
}
