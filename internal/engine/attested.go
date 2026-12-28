package engine

import (
	"fmt"
	"slices"
	"strings"
)

// attested is what the commits of a pull request say about its checks, before trib runs any.
type attested struct {
	passed, all int
	lines       []string // one for each check
}

// attests finds that out, by the same rules as landing. That can still be different, because
// landing looks at the files as they are together with the target.
func (t *Trib) attests(sha, target string) (attested, error) {
	config, err := t.repo.config(sha)
	if err != nil || config.Stages[0].Environment != "" {
		return attested{}, err
	}
	t.mutes.of(target)
	found, _, err := t.evidenceBeyond(sha, target)
	if err != nil {
		return attested{}, err
	}
	checks, err := t.planChecks(config, config.Stages[0], sha, found)
	if err != nil {
		return attested{}, err
	}
	past, err := t.repo.past(sha)
	if err != nil {
		return attested{}, err
	}
	head, err := t.repo.newest(target)
	if err != nil {
		return attested{}, err
	}
	by := map[string]*pastCommit{}
	for _, c := range past {
		by[c.sha] = c
	}
	a := attested{all: len(checks)}
	for _, c := range checks {
		said := "runs before this lands"
		if c.miss != "" {
			said += ", because " + c.miss
		}
		if from := by[c.evidence]; from != nil {
			a.passed++
			there, err := t.repo.contains(head, from.sha)
			if err != nil {
				return attested{}, err
			}
			said = "passed on " + target + " with the same files"
			if !there {
				said = from.attests(c)
			}
		}
		a.lines = append(a.lines, c.name+": "+said)
	}
	return a, nil
}

// attests says who ran a check that passed on a commit of somebody's work, and how that went.
func (p *pastCommit) attests(c plannedCheck) string {
	who := "whoever made it"
	if makers := readMakers(said(p.message, agentTrailer), nil); len(makers.Agents) > 0 {
		who = makers.Agents[0].Name
	}
	i := slices.IndexFunc(p.proofs, func(e evidence) bool { return e.key == c.key })
	text := "passed"
	if i >= 0 {
		text = p.proofs[i].passed()
	}
	return fmt.Sprintf("%s, run by %s for %s", text, who, short(p.sha))
}

func (e evidence) passed() string {
	text := "passed"
	if e.run > 0 {
		text += " in " + round(e.run).String()
	}
	if e.on != "" {
		text += " on " + string(e.on)
	}
	if e.failed > 0 {
		text += " after it failed " + plural(e.failed, "time")
	}
	return text
}

func (a attested) String() string {
	if a.passed == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d checks already passed", a.passed, a.all)
}

// details has nothing to say if nobody ran anything.
func (a attested) details() string {
	if a.passed == 0 {
		return ""
	}
	return "Checks, as the commits say:\n" + strings.Join(a.lines, "\n")
}
