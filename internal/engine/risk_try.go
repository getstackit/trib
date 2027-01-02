package engine

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/protocol"
)

// RiskTrial says what to ask the hook for risk about, and what to pretend.
type RiskTrial struct {
	Branch   string   // the current one if empty
	Use      string   // the hook, or the path of a program, instead of the one in trib.yaml
	Queued   string   // agent or person, instead of who did or would hand it over
	Approved []string // who approved it, besides those who did
}

// RiskTrialResult is what the hook heard and said, and what trib would do with that.
type RiskTrialResult struct {
	Program  string              `json:"program"`
	Question adapter.RiskRequest `json:"question"`
	Answer   *adapter.Risk       `json:"answer,omitempty"` // nothing if it left the work out
	Risk     *Risk               `json:"risk,omitempty"`   // what trib keeps of that
	Required bool                `json:"required,omitempty"`
	Held     string              `json:"held,omitempty"` // why the work would wait
}

// TryRisk asks a project's hook for risk about a branch as the machine landing work does, but
// here, and changes nothing. The branch needn't be handed over or pushed.
func (t *Trib) TryRisk(ctx context.Context, target string, try RiskTrial) (*RiskTrialResult, error) {
	branch := try.Branch
	if branch == "" {
		on, err := t.repo.commands().CurrentBranch(ctx)
		if err != nil {
			return nil, fmt.Errorf("name a branch to ask about: %w", err)
		}
		branch = on
	}
	ref, _, err := t.sync(ctx, target)
	if err != nil {
		return nil, err
	}
	head, err := t.repo.commit(ref)
	if err != nil {
		return nil, err
	}
	settings, err := t.repo.config(head)
	if err != nil {
		return nil, err
	}
	hook := settings.Hooks[config.RiskHook]
	result := &RiskTrialResult{Required: hook.Required}
	name := try.Use
	switch {
	case strings.ContainsRune(name, filepath.Separator):
		if result.Program, err = filepath.Abs(name); err != nil {
			return nil, err
		}
	case name == "" && hook.Use == "":
		return nil, fmt.Errorf("trib.yaml on %s has no hook for risk, so name one with -use", target)
	default:
		if name == "" {
			name = hook.Use
		}
		if !config.ValidName(name) {
			return nil, fmt.Errorf("%q can't be the name of a hook, and the path of a program needs a /, such as ./%s", name, name)
		}
		result.Program = "trib-hook-" + name
	}
	sha, err := t.repo.ref(git.Branch(branch).String())
	if err == nil && sha == "" {
		sha, err = t.repo.ref(t.repo.at(branch))
	}
	if err != nil {
		return nil, err
	}
	if sha == "" {
		return nil, fmt.Errorf("there is no branch %q", branch)
	}
	u, err := t.repo.indexTips(target, head, queueScan{tips: []tip{{sha: sha, branch: branch}}})
	if err != nil {
		return nil, err
	}
	work, ok := u.commits[sha]
	if !ok {
		return nil, fmt.Errorf("%s has nothing that %s doesn't have", branch, target)
	}
	scan, err := t.repo.scan(target, head)
	if err != nil {
		return nil, err
	}
	q := Request{SHA: sha, Branch: branch, Title: work.title, Author: work.author, handedBy: t.by}
	if i := slices.IndexFunc(scan.requests, func(q Request) bool { return q.SHA == sha }); i >= 0 {
		q = scan.requests[i]
	}
	if !q.ordinary() {
		return nil, errors.New("trib doesn't ask the hook about hotfixes, or about what it reverts itself")
	}
	report := &QueueReport{}
	if err := t.repo.readReport(protocol.Queue+target, report); err != nil {
		return nil, err
	}
	var v reviewed
	if p := report.Pulls; p != nil && p.Error == "" {
		if v, err = t.repo.reviewed(p, u, sha); err != nil {
			return nil, err
		}
	}
	if len(try.Approved) > 0 {
		if len(v.pulls) == 0 {
			v.pulls = []LandedPull{{}}
		}
		for i := range v.pulls {
			for _, who := range try.Approved {
				if !slices.Contains(v.pulls[i].Approved, who) {
					v.pulls[i].Approved = append(slices.Clip(v.pulls[i].Approved), who)
				}
			}
		}
		v.review = reviewOf(v.pulls)
		v.tip = v.review
	}
	files, err := t.repo.changes(head, []Request{q})
	if err != nil {
		return nil, err
	}
	about := riskWork(u, q, v, files[sha])
	if try.Queued != "" {
		about.Queued = try.Queued
	}
	result.Question = t.repo.riskRequest(target, head)
	result.Question.Work = []adapter.RiskWork{about}
	var answer adapter.RiskAnswer
	if err := t.repo.askSlowly(ctx, riskTimeout, result.Program, result.Question, &answer); errors.Is(err, errNotInstalled) {
		return nil, fmt.Errorf("%w here; -use takes the path of a program too", err)
	} else if err != nil {
		return nil, fmt.Errorf("the hook failed: %w", err)
	}
	for _, w := range answer.Work {
		if w.Commit == sha {
			risk := riskSaid(w, name, "")
			result.Answer, result.Risk = &w, &risk
			result.Held, _ = risk.holds(settings, target)
		}
	}
	if result.Answer == nil && result.Required {
		result.Held = "the hook said nothing about this, and trib.yaml requires its answer"
	}
	return result, nil
}
