// Command trib-hook-policy applies the target branch's declarative risk rules.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/git"
)

const policyFile = ".trib/risk.yaml"

type policy struct {
	Rules []rule `yaml:"rules"`
}

type rule struct {
	Files  []string `yaml:"files"`
	Review string   `yaml:"review"`
	Checks []string `yaml:"checks"`
	Alone  bool     `yaml:"alone"`
}

func main() {
	if err := run(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, in io.Reader, out io.Writer) error {
	var req adapter.RiskRequest
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return err
	}
	if req.Version != adapter.Version || req.Event != "risk" || !git.IsID(req.Head) {
		return errors.New("expected a risk request with a target commit")
	}
	data, err := (git.Repository{}).Blob(ctx, req.Head+":"+policyFile)
	if err != nil {
		return fmt.Errorf("reading %s at %s: %w", policyFile, req.Head, err)
	}
	p, err := parse(data)
	if err != nil {
		return fmt.Errorf("%s: %w", policyFile, err)
	}
	answer := adapter.RiskAnswer{Work: make([]adapter.Risk, 0, len(req.Work))}
	for _, w := range req.Work {
		answer.Work = append(answer.Work, p.judge(req.Head, w))
	}
	return json.NewEncoder(out).Encode(answer)
}

func parse(data string) (policy, error) {
	var p policy
	d := yaml.NewDecoder(strings.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(&p); err != nil {
		return p, err
	}
	if !errors.Is(d.Decode(new(any)), io.EOF) || len(p.Rules) == 0 {
		return p, errors.New("expected one document with a nonempty rules list")
	}
	for i, r := range p.Rules {
		if err := r.validate(); err != nil {
			return p, fmt.Errorf("rule %d: %w", i+1, err)
		}
	}
	return p, nil
}

func (r rule) validate() error {
	if len(r.Files) == 0 {
		return errors.New("missing files")
	}
	if r.Review != "" && r.Review != "required" && r.Review != "independent" {
		return errors.New("review must be required or independent")
	}
	if r.Review == "" && !r.Alone && len(r.Checks) == 0 {
		return errors.New("specify review, checks or alone")
	}
	for _, check := range r.Checks {
		if !config.ValidName(check) {
			return fmt.Errorf("invalid check name %q", check)
		}
	}
	for _, f := range r.Files {
		base, _ := strings.CutSuffix(f, "/**")
		if strings.TrimSpace(f) == "" || path.IsAbs(f) || path.Clean(f) != f || f == "." || f == ".." || strings.HasPrefix(f, "../") || strings.HasPrefix(f, "!") {
			return fmt.Errorf("expected a path from the repository root, got %q", f)
		}
		if strings.Contains(base, "**") && f != "**" {
			return fmt.Errorf("invalid pattern %q: use ** by itself or as a final /**", f)
		}
		if _, err := path.Match(base, ""); err != nil {
			return fmt.Errorf("%q: %w", f, err)
		}
	}
	return nil
}

func (r rule) matches(file string) bool {
	for _, pattern := range r.Files {
		if pattern == "**" {
			return true
		}
		base, tree := strings.CutSuffix(pattern, "/**")
		name := file
		if tree {
			// A pattern before /** matches a fixed number of path components.
			n := strings.Count(base, "/") + 1
			parts := strings.SplitN(file, "/", n+1)
			if len(parts) <= n {
				continue
			}
			name = strings.Join(parts[:n], "/")
		}
		if ok, _ := path.Match(base, name); ok {
			return true
		}
	}
	return false
}

// Accumulate every matching rule. An approved parent doesn't approve the tip.
func (p policy) judge(head string, w adapter.RiskWork) adapter.Risk {
	a := adapter.Risk{Commit: w.Commit, ForHead: head, Level: "usual"}
	pending := map[string]bool{}
	for _, r := range p.Rules {
		i := slices.IndexFunc(w.Files, r.matches)
		if i < 0 {
			continue
		}
		file := w.Files[i]
		a.Level = "high"
		if a.Reason == "" {
			a.Reason = "changes " + file
		}
		a.Alone = a.Alone || r.Alone
		for _, check := range r.Checks {
			if !slices.Contains(a.Checks, check) {
				a.Checks = append(a.Checks, check)
			}
		}
		if r.Review == "" || w.TipReview == "reviewed" || r.Review == "required" && w.TipReview == "own" {
			continue
		}
		for _, name := range w.Files[i:] {
			if !pending[name] && r.matches(name) {
				pending[name] = true
				a.ApprovalFiles = append(a.ApprovalFiles, name)
			}
		}
		switch r.Review {
		case "independent":
			a.PageReview = false
			a.Approval = file + " needs approval from someone other than the pull request author"
		case "required":
			if a.Approval == "" {
				a.PageReview = true
				a.Approval = file + " needs approval"
			}
		}
	}
	return a
}
