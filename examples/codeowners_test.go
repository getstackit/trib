// Package examples has programs that teams can copy.
package examples

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
)

const owners = `# who looks after what
*              @lead
/docs/*        @writer
/payments/     @acme/payments @kim
*.sql          @dba   # wherever they are
/apps/**/gen   @bot
/payments/README.md
`

// A team's copy with its own rules, in a repository with those owners.
func codeowners(t *testing.T) func(...adapter.RiskWork) map[string]adapter.Risk {
	t.Helper()
	for _, name := range []string{"python3", "git"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skip(err)
		}
	}
	program, err := os.ReadFile("trib-hook-codeowners")
	if err != nil {
		t.Fatal(err)
	}
	mine := string(program)
	for from, to := range map[string]string{
		"\nTEAMS = {}\n":             "\nTEAMS = {'@acme/payments': ['Ann']}\n",
		"\nCHECKS_FOR_PEOPLE = {}\n": "\nCHECKS_FOR_PEOPLE = {'/payments/': ['scan']}\n",
	} {
		if !strings.Contains(mine, from) {
			t.Fatalf("the example has no %q", from)
		}
		mine = strings.Replace(mine, from, to, 1)
	}
	dir, hook := t.TempDir(), filepath.Join(t.TempDir(), "hook")
	for file, text := range map[string]string{hook: mine, filepath.Join(dir, "CODEOWNERS"): owners} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "own"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return func(work ...adapter.RiskWork) map[string]adapter.Risk {
		t.Helper()
		in, err := json.Marshal(adapter.RiskRequest{Version: adapter.Version, Event: "risk", Branch: "main", Head: "HEAD", Work: work})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("python3", hook)
		cmd.Dir, cmd.Stdin, cmd.Stderr = dir, strings.NewReader(string(in)), os.Stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		var answer adapter.RiskAnswer
		if err := json.Unmarshal(out, &answer); err != nil {
			t.Fatalf("%v in %s", err, out)
		}
		found := map[string]adapter.Risk{}
		for _, r := range answer.Work {
			found[r.Commit] = r
		}
		return found
	}
}

func TestCodeownersHaveToApprove(t *testing.T) {
	t.Parallel()
	ask := codeowners(t)
	pull := func(by string, approved ...string) adapter.RiskPull {
		return adapter.RiskPull{By: by, Approved: approved}
	}
	cases := map[string]struct {
		files  []string
		queued string
		pulls  []adapter.RiskPull
		want   string // for an approval
		checks string
	}{
		"nobody approved":             {files: []string{"main.go"}, want: "needs @lead for main.go"},
		"the owner did":               {files: []string{"a/main.go"}, pulls: []adapter.RiskPull{pull("bo", "Lead")}},
		"somebody else did":           {files: []string{"main.go"}, pulls: []adapter.RiskPull{pull("bo", "kim")}, want: "needs @lead for main.go"},
		"owners' own work":            {files: []string{"main.go"}, pulls: []adapter.RiskPull{pull("lead", "lead")}, want: "needs @lead for main.go"},
		"somebody in the team":        {files: []string{"payments/a/b.go"}, pulls: []adapter.RiskPull{pull("bo", "ann")}},
		"two owners, one approval":    {files: []string{"payments/b.go", "x/y.sql"}, pulls: []adapter.RiskPull{pull("bo", "kim")}, want: "needs @dba for x/y.sql"},
		"two owners approved":         {files: []string{"payments/b.go", "x/y.sql"}, pulls: []adapter.RiskPull{pull("bo", "kim", "dba")}},
		"right in the folder":         {files: []string{"docs/a.md"}, want: "needs @writer for docs/a.md"},
		"further down":                {files: []string{"docs/a/b.md"}, want: "needs @lead for docs/a/b.md"},
		"folders in between":          {files: []string{"apps/x/y/gen/z.go"}, want: "needs @bot for apps/x/y/gen/z.go"},
		"half of a stack":             {files: []string{"main.go"}, pulls: []adapter.RiskPull{pull("bo", "lead"), pull("bo")}, want: "needs @lead for main.go"},
		"nobody owns it":              {files: []string{"payments/README.md"}, checks: "scan"},
		"nor this, from an agent":     {files: []string{"payments/README.md"}, queued: "agent", want: "an agent queued it, so somebody has to approve it"},
		"an agent's, somebody looked": {files: []string{"payments/README.md"}, queued: "agent", pulls: []adapter.RiskPull{pull("bo", "cy")}},
		"a person's needs more":       {files: []string{"payments/b.go"}, pulls: []adapter.RiskPull{pull("bo", "kim")}, checks: "scan"},
	}
	var work []adapter.RiskWork
	for name, c := range cases {
		if c.checks != "" {
			c.queued = "person"
		}
		work = append(work, adapter.RiskWork{Commit: name, Files: c.files, Queued: c.queued, Pulls: c.pulls})
	}
	got := ask(work...)
	for name, c := range cases {
		if r, ok := got[name]; !ok || r.Approval != c.want || strings.Join(r.Checks, " ") != c.checks {
			t.Errorf("%s: got %+v, want approval %q and checks %q", name, r, c.want, c.checks)
		}
	}
}
