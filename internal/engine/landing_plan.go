package engine

import (
	"errors"
	"fmt"
	"slices"
)

// A landingPlan pins the base and the merges selected for verification.
type landingPlan struct {
	head         string
	result       *attempt
	merges       mergedBatch
	verification *plan
}

// planLanding creates Git objects without moving refs. Conflicts and invalid
// configuration go on the attempt even when there's nothing to check.
func (l *lander) planLanding(chosen chosenWork, a *attempt) (*landingPlan, error) {
	head, merges := chosen.head, chosen.prepared()
	if len(merges) == 0 {
		m := merging{lander: l, head: head}
		for _, q := range chosen.requests() {
			if err := m.add(q); err != nil {
				return nil, err
			}
		}
		for i := range m.conflicts {
			m.conflicts[i].Run = string(a.run.ID)
		}
		a.conflicts = append(a.conflicts, m.conflicts...)
		merges = m.merges
	}
	if len(merges) == 0 {
		return nil, nil
	}
	a.work, a.tree = merges.requests(), merges.tree()
	l.startRun(a.run, a.work, l.checkedBefore(a.work))
	fmt.Fprintf(l.out, "landing %s\n", describe(a.work))
	required, err := l.requirements(head, a.tree, a.work)
	if err != nil {
		if _, invalid := errors.AsType[landingConfigError](err); invalid {
			a.outcome = &failedLanding{why: err.Error()}
			return nil, nil
		}
		return nil, err
	}
	p, err := required.planAt(l.Trib, merges.tip())
	if err != nil {
		return nil, err
	}
	previous := l.batch.search().failuresFor(a.work)
	for i := range p.checks {
		c := &p.checks[i]
		c.telling = len(a.work) == 1 || pinpoints(*c, p.checks)
		c.once = len(a.work) > 1 || l.canWait(a)                    // nothing is handed back for that yet
		c.second = l.canWait(a) && slices.Contains(previous, c.key) // it failed among other work
	}
	return &landingPlan{head: head, result: a, merges: merges, verification: p}, nil
}

// A landingConfigError goes back to whoever submitted the work. A watcher
// aimed at an environment instead needs its own stage selection corrected.
type landingConfigError struct{ error }

type landingRequirements struct {
	config *Config
	stage  Stage
	work   []Request
}

// requirements selects checks from the merged tree, including any the risk
// hook added. An overtaking candidate can be ruled out before making a commit.
func (l *lander) requirements(head, tree string, work []Request) (*landingRequirements, error) {
	config, err := l.repo.config(tree)
	if err != nil {
		return nil, landingConfigError{err}
	}
	stage, err := l.stageOf(config, head, work[0].skipped)
	if err != nil {
		return nil, landingConfigError{err}
	}
	for _, name := range l.asks(work) {
		if slices.Contains(stage.Checks, name) {
			continue
		}
		if _, ok := config.Checks[name]; !ok {
			return nil, landingConfigError{fmt.Errorf("the risk hook asks for the check %q, which the trib.yaml of this work doesn't have", name)}
		}
		stage.Checks = append(slices.Clip(stage.Checks), name)
	}
	if stage.Environment != "" {
		return nil, fmt.Errorf("%s checks what is running, so it can't check work before it lands", stage.Name)
	}
	return &landingRequirements{config: config, stage: stage, work: work}, nil
}

// planAt uses the same requests for evidence as for selecting checks.
func (r *landingRequirements) planAt(t *Trib, tip string) (*plan, error) {
	return t.planCommit(tip, r.config, r.stage, r.work...)
}

// stageOf returns the stage that work has to pass before it lands.
func (l *lander) stageOf(config *Config, head string, skipped []string) (Stage, error) {
	if l.hotfix != "" {
		rules, err := l.repo.hotfixRules(l.main, l.hotfix, head)
		if err != nil {
			return Stage{}, err
		}
		return rules.before(config, skipped)
	}
	return config.Stage(l.stage)
}
