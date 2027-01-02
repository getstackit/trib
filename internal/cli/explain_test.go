package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/engine"
)

func TestWriteExplanation(t *testing.T) {
	e := &engine.Explanation{Branch: "origin/main", Commit: "0123456789", Breaks: []engine.Break{}}
	render := func(only string, json bool) string {
		t.Helper()
		var out strings.Builder
		if err := writeExplanation(&out, e, only, json); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if got := render("", false); got != "nothing is broken on origin/main at 01234567\n" {
		t.Fatal(got)
	}
	if got := render("topic", false); got != "nothing about topic is broken\n" {
		t.Fatal(got)
	}
	if got := render("", true); got != `{
  "repo": "",
  "branch": "origin/main",
  "commit": "0123456789",
  "taken": "0001-01-01T00:00:00Z",
  "breaks": []
}
` {
		t.Fatal(got)
	}
	e.Breaks = []engine.Break{
		{Kind: "broken", Why: "good failed on origin/main", Suspects: []engine.Commit{{SHA: "abc", Title: "add broken", Author: "t"}}, Output: "it is broken\n", Reproduce: []string{"git switch -c mend-abc"}},
		{Kind: "handed-back", Why: "conflict"},
	}
	if got := render("", false); got != `BROKEN: good failed on origin/main

  it could be:
    abc add broken (t)

  output:
    it is broken

  to reproduce it:
    git switch -c mend-abc

HANDED BACK: conflict
` {
		t.Fatal(got)
	}
}

func TestWriteHowACheckRan(t *testing.T) {
	at := time.Date(2027, 1, 2, 3, 3, 29, 0, time.Local)
	var out strings.Builder
	writeBreak(&out, engine.Break{Kind: "leftovers", Why: "page failed from nothing", Checks: []engine.BrokenCheck{{Name: "page", Usual: 177, Runs: []engine.CheckRun{
		{Time: at, Seconds: 577.4, Tests: []string{"a", "b", "c", "d", "e"}},
		{Time: at.Add(time.Hour), Seconds: 170, Passed: true},
	}}}})
	if got := out.String(); got != `LEFTOVERS: page failed from nothing

  page ran 2 times on the same files, and usually passes in 2m57s:
    2027-01-02 03:03:29  failed in 9m37.4s: a, b, c and 2 more
    2027-01-02 04:03:29  passed in 2m50s
` {
		t.Fatal(got)
	}
}
