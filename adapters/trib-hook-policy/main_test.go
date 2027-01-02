package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
)

func TestTribsPolicy(t *testing.T) {
	data, err := os.ReadFile("../../" + policyFile)
	if err != nil {
		t.Fatal(err)
	}
	p, err := parse(string(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		file, tip string
		held      bool
	}{
		{"trib.yaml", "", true},
		{"trib.yaml", "none", true},
		{"trib.yaml", "own", false},
		{"trib.yaml", "reviewed", false},
		{".trib/risk.yaml", "", true},
		{".trib/risk.yaml", "none", true},
		{".trib/risk.yaml", "own", false},
		{".trib/risk.yaml", "reviewed", false},
		{".trib/risk.yaml.example", "none", false},
		{"dir/trib.yaml", "none", false},
		{"trib.yaml.example", "none", false},
		{"README.md", "none", false},
	} {
		// The stack as a whole can have an approval even if the tip has none.
		w := adapter.RiskWork{Commit: "tip", Files: []string{tc.file}, Review: "reviewed", TipReview: tc.tip}
		a := p.judge("base", w)
		var files []string
		if tc.held {
			files = w.Files
		}
		if !slices.Equal(a.ApprovalFiles, files) || a.Commit != w.Commit || a.ForHead != "base" ||
			a.PageReview != tc.held || (a.Approval != "") != tc.held || a.Alone || len(a.Checks) != 0 {
			t.Errorf("%+v got %+v", w, a)
		}
	}
	t.Run("both protected files in one change", func(t *testing.T) {
		w := adapter.RiskWork{Commit: "tip", Files: []string{".trib/risk.yaml", "README.md", "trib.yaml"}, TipReview: "none"}
		want := []string{".trib/risk.yaml", "trib.yaml"}
		if a := p.judge("base", w); !a.PageReview || a.Approval == "" || !slices.Equal(a.ApprovalFiles, want) {
			t.Fatalf("expected one review covering %v, got %+v", want, a)
		}
		w.TipReview = "reviewed"
		if a := p.judge("base", w); a.PageReview || a.Approval != "" || len(a.ApprovalFiles) != 0 {
			t.Errorf("approval did not clear both paths: %+v", a)
		}
	})
}

func TestRulesCombine(t *testing.T) {
	p, err := parse("rules:\n  - {files: ['services/*/auth/**'], review: independent, checks: [scan]}\n  - {files: ['*.go', '*.js'], review: required, checks: [scan, vet]}\n  - {files: ['**'], alone: true}")
	if err != nil {
		t.Fatal(err)
	}
	w := adapter.RiskWork{Files: []string{"services/a/auth/sub/a.go", "main.js"}}
	for _, tip := range []string{"none", "own", "reviewed"} {
		w.TipReview = tip
		a := p.judge("base", w)
		if a.PageReview || !a.Alone || !slices.Equal(a.Checks, []string{"scan", "vet"}) || strings.Contains(a.Approval, "other than") != (tip != "reviewed") {
			t.Errorf("tip %q got %+v", tip, a)
		}
	}
	a := p.judge("base", adapter.RiskWork{Files: []string{"services/a/other/auth/a.go"}})
	if !a.Alone || a.Approval != "" || len(a.Checks) != 0 {
		t.Errorf("unexpected recursive match %+v", a)
	}
}

func TestInvalidRules(t *testing.T) {
	for _, rule := range []string{
		"{}", "{review: required}", "{files: [x]}", "{files: [x], reveiw: required, alone: true}",
		"{files: [x], review: yes}", "{files: [x], checks: ['']}", "{files: ['['], alone: true}",
		"{files: ['../x'], alone: true}", "{files: ['/x'], alone: true}", "{files: ['a/**/b'], alone: true}",
		"{files: [x], alone: true}\n---\n{}",
	} {
		if _, err := parse("rules:\n  - " + rule); err == nil {
			t.Errorf("accepted %q", rule)
		}
	}
}

func TestApprovalFiles(t *testing.T) {
	p, err := parse("rules:\n  - {files: ['*.go'], review: required}\n  - {files: [auth.go], review: independent}\n  - {files: [docs], alone: true}")
	if err != nil {
		t.Fatal(err)
	}
	for tip, want := range map[string][]string{"none": {"auth.go", "code.go"}, "own": {"auth.go"}, "reviewed": nil} {
		a := p.judge("main", adapter.RiskWork{Files: []string{"docs", "auth.go", "code.go"}, TipReview: tip})
		if !slices.Equal(a.ApprovalFiles, want) || a.PageReview || (a.Approval == "") != (len(want) == 0) {
			t.Errorf("for %s got %+v", tip, a)
		}
	}
}
