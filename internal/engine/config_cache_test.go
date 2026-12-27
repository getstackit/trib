package engine

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	cfg "github.com/getstackit/trib/internal/config"
)

func TestConfigsAreRememberedApart(t *testing.T) {
	var c configCache
	file := func(n int) string {
		return fmt.Sprintf("checks:\n  good: \"true\"\n  c%d: \"true\"\nstages:\n  - name: fast\n    checks: [good, c%d]\n", n, n)
	}
	for n := range mostConfigs + 5 {
		if got, err := c.parse(file(n)); err != nil || got.Stages[0].Checks[1] != fmt.Sprint("c", n) {
			t.Fatalf("%+v, %v", got, err)
		}
	}
	if len(c.last) != mostConfigs {
		t.Errorf("it has %d", len(c.last))
	}
	last := file(mostConfigs + 4)
	want, err := cfg.Parse([]byte(last))
	if err != nil {
		t.Fatal(err)
	}
	mine, _ := c.parse(last)
	delete(mine.Checks, "good")
	mine.Stages[0].Checks[0], mine.Stages[0].Uses[0].Name, mine.Stages[0].Name = "other", "other", "other"
	if got, err := c.parse(last); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("a change got into what others read: %+v, %v", got, err)
	}
	if _, err := c.parse("stages: 1"); err == nil {
		t.Error("a broken file went through")
	}
}

// Somebody may add a project to a watcher before its trib.yaml has landed.
func TestAMissingConfigIsSaidPlainly(t *testing.T) {
	f := newFixture(t)
	f.git("rm", "-q", "--ignore-unmatch", "trib.yaml")
	f.git("commit", "-q", "--allow-empty", "-m", "no trib.yaml")
	_, err := f.repo.config("HEAD")
	if err == nil || !strings.Contains(err.Error(), "there is no trib.yaml in HEAD") || strings.Contains(err.Error(), "exit status") {
		t.Errorf("said %v", err)
	}
	if _, err := f.repo.config("nowhere"); err == nil || !strings.Contains(err.Error(), "reading trib.yaml") {
		t.Errorf("without such a commit it said %v", err)
	}
}
