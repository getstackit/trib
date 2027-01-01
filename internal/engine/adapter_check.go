package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	cfg "github.com/getstackit/trib/internal/config"
)

// ErrAdapter says that an adapter breaks a rule. What it was is in the output.
const ErrAdapter RejectionError = "the adapter doesn't keep to the contract in ADAPTERS.md"

// adapterCheck puts an adapter to the test. It only asks questions that change nothing.
type adapterCheck struct {
	*Trib
	program string
	broken  bool
	silent  error // why it couldn't answer, which the contract allows
}

// question is one that an adapter has to answer, and where the answer goes.
type question struct {
	ask    string
	fields map[string]any
	answer func() adapter.Answer
}

func (q question) json(changes map[string]any) []byte {
	all := map[string]any{"version": adapter.Version, "ask": q.ask}
	maps.Copy(all, q.fields)
	maps.Copy(all, changes)
	data, _ := json.Marshal(all)
	return data
}

// CheckAdapter runs an adapter the way that trib does, and says which rules of the contract
// it keeps to. stage is only for deploy, which otherwise takes the ones in trib.yaml.
func (t *Trib) CheckAdapter(ctx context.Context, seam, name, branch, stage string) error {
	seams := []string{"stacks", "forge", "deploy", "workers", "merge", "exec", "fix", "graph", "pack"}
	if !slices.Contains(seams, seam) {
		return fmt.Errorf("there is no kind of adapter called %q, only %s", seam, strings.Join(seams, ", "))
	}
	if !cfg.ValidName(name) {
		return fmt.Errorf("%q can't be the name of an adapter, which has only lowercase letters, digits, - and _", name)
	}
	c := &adapterCheck{Trib: t, program: "trib-" + seam + "-" + name}
	nonsense := question{ask: "nothing"}.json(nil)
	c.refuses(ctx, "a question it can't know", nonsense)
	if c.silent != nil {
		return c.silent
	}
	var questions []question
	switch seam {
	case "stacks", "forge":
		q, err := t.aboutBranches(ctx, seam, branch)
		if err != nil {
			return err
		}
		questions = append(questions, q)
	case "pack":
		questions = append(questions, question{"plan", map[string]any{"run": "true"}, func() adapter.Answer { return &adapter.PackAnswer{} }})
	case "graph":
		tree, err := t.repo.tree("HEAD")
		if err != nil {
			return err
		}
		config, err := t.repo.config(tree)
		if err != nil {
			return err
		}
		g := graphRequest(config, tree, []string{}, false)
		questions = append(questions, question{"graph", map[string]any{
			"tree": g.Tree, "files": g.Files, "planned": g.Planned, "checks": g.Checks, "supports_nodes": g.SupportsNodes,
		}, func() adapter.Answer { return &adapter.GraphAnswer{} }})
	case "merge":
		questions = append(questions, question{"merge", map[string]any{"files": []adapter.ConflictFile{
			{Path: "words.txt", Base: "one\n", Ours: "two\n", Theirs: "three\n"},
		}}, func() adapter.Answer { return &adapter.MergeAnswer{} }})
	case "deploy":
		stages, err := t.deployedBy(name, branch, stage)
		if err != nil {
			return err
		}
		for _, s := range stages {
			questions = append(questions, question{"running", map[string]any{"stage": s}, func() adapter.Answer { return &adapter.RunningAnswer{} }})
		}
	}
	for _, q := range questions {
		c.refuses(ctx, fmt.Sprintf("%q in a version from the future", q.ask), q.json(map[string]any{"version": 1 << 30}))
		c.answers(ctx, q)
	}
	switch seam {
	case "forge":
		c.doubtsNews(ctx)
	case "stacks":
		c.say("not tried", `"prepare" and "finish", because those change pull requests`)
	case "deploy":
		c.say("not tried", `"deploy", because that would deploy something`)
	case "fix":
		c.say("not tried", `"fix", because that would start a repair`)
	case "exec":
		c.say("not tried", `"exec", because that would run something there`)
	case "workers":
		c.say("not tried", `"workers", because that would start or stop some`)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if c.broken {
		return ErrAdapter
	}
	if c.silent != nil {
		return fmt.Errorf("the rest can't be checked until it can answer: %w", c.silent)
	}
	return nil
}

func (c *adapterCheck) say(how, what string) { fmt.Fprintf(c.out, "%-9s  %s\n", how, what) }

func (c *adapterCheck) wrong(format string, args ...any) {
	c.broken = true
	c.say("wrong", fmt.Sprintf(format, args...))
}

// Only a nonzero exit status can count as a refusal. A timeout, signal
// or other failure to run the adapter says nothing about its answer.
func (c *adapterCheck) interrupted(what string, err error) bool {
	if err == nil || exitCode(err) > 0 {
		return false
	}
	c.silent = err
	c.say("not tried", fmt.Sprintf("%s: %v", what, err))
	return true
}

// refuses checks that the adapter fails, instead of answering something else.
func (c *adapterCheck) refuses(ctx context.Context, what string, input []byte) {
	said, err := c.repo.runAdapter(ctx, adapterTimeout, c.program, input, adapterEnv())
	if c.interrupted(what, err) {
		return
	}
	if err == nil {
		c.wrong("%s: it has to exit with another status than 0, and it answered %s", what, quoted(said))
		return
	}
	c.say("ok", what+" is refused")
}

// answers checks that it answers a question, that this does no harm if it happens again, and
// that it doesn't make something up if it has none of its settings.
func (c *adapterCheck) answers(ctx context.Context, q question) {
	ask := func(input []byte, env []string) (took time.Duration, said []byte, failed, wrong error) {
		start := time.Now()
		said, failed = c.repo.runAdapter(ctx, adapterTimeout, c.program, input, env)
		if failed == nil {
			wrong = adapter.Read(said, q.answer())
		}
		return time.Since(start), said, failed, wrong
	}
	took, said, failed, wrong := ask(q.json(nil), adapterEnv())
	switch {
	case failed != nil:
		c.silent = failed
		c.say("not tried", fmt.Sprintf("%q, because it fails here: %v", q.ask, failed))
		return
	case wrong != nil:
		c.wrong("%q: %v, in %s", q.ask, wrong, quoted(said))
	default:
		c.say("ok", fmt.Sprintf("%q is answered in %s, with %s", q.ask, took.Round(time.Millisecond), quoted(said)))
		_, said, failed, wrong = ask(q.json(map[string]any{"new-in-trib": true}), adapterEnv())
		if c.interrupted(fmt.Sprintf("%q with a field it doesn't know", q.ask), failed) {
			return
		}
		if failed != nil || wrong != nil {
			c.wrong("%q again, with a field it doesn't know: %v, in %s", q.ask, errors.Join(failed, wrong), quoted(said))
		} else {
			c.say("ok", fmt.Sprintf("%q is answered again, with a field it doesn't know", q.ask))
		}
	}
	if len(adapterEnv()) == 0 {
		c.say("not tried", fmt.Sprintf("%q without its settings, because no %s* variable is set", q.ask, adapter.PrivatePrefix))
		return
	}
	switch _, said, failed, wrong := ask(q.json(nil), nil); {
	case c.interrupted(fmt.Sprintf("%q without its settings", q.ask), failed):
		return
	case failed != nil:
		c.say("ok", fmt.Sprintf("%q without its settings fails", q.ask))
	case wrong != nil:
		c.wrong("%q without its settings: it has to fail or to answer, but %v, in %s", q.ask, wrong, quoted(said))
	default:
		c.say("ok", fmt.Sprintf("%q is answered without its settings too", q.ask))
	}
}

// doubtsNews checks that a forge's adapter doesn't believe just anyone.
func (c *adapterCheck) doubtsNews(ctx context.Context) {
	q := question{ask: "news", fields: map[string]any{
		"headers": map[string]string{"content-type": "application/json", "x-github-event": "push"},
		"body":    []byte(`{"ref": "refs/heads/work"}`)}}
	said, err := c.repo.runAdapter(ctx, adapterTimeout, c.program, q.json(nil), adapterEnv())
	if c.interrupted(`"news" that nobody signed`, err) {
		return
	}
	if err != nil {
		c.say("ok", fmt.Sprintf(`"news" that nobody signed isn't believed: %v`, err))
		return
	}
	var answer adapter.NewsAnswer
	if err := adapter.Read(said, &answer); err != nil {
		c.wrong(`"news": %v, in %s`, err, quoted(said))
	} else if !answer.Refused {
		c.wrong(`"news" that nobody signed: it has to be refused, and it answered %s`, quoted(said))
	} else {
		c.say("ok", `"news" that nobody signed is refused`)
	}
}

// aboutBranches is what trib asks about the work that hasn't landed.
func (t *Trib) aboutBranches(ctx context.Context, seam, branch string) (question, error) {
	ref, shared, err := t.sync(ctx, branch)
	if err != nil {
		return question{}, err
	}
	if !shared {
		return question{}, errors.New("this adapter is about branches on a remote named origin, and there is none")
	}
	u, err := t.repo.unlanded(branch, ref)
	if err != nil {
		return question{}, err
	}
	fields := map[string]any{"remote": remoteName, "target": branch, "branches": append([]string{}, u.branches()...)}
	if seam == "stacks" {
		return question{"stacks", fields, func() adapter.Answer { return &adapter.StacksAnswer{} }}, nil
	}
	return question{"pulls", fields, func() adapter.Answer { return &adapter.PullsAnswer{} }}, nil
}

// deployedBy returns the stages that an adapter deploys to.
func (t *Trib) deployedBy(name, branch, stage string) (stages []string, err error) {
	if stage != "" {
		return []string{stage}, nil
	}
	config, err := t.repo.config(t.Here(branch))
	if err != nil {
		return nil, err
	}
	for _, s := range config.Stages {
		if slices.Contains(s.Deploy, name) && !config.IsStep(name) {
			stages = append(stages, s.Name)
		}
	}
	if len(stages) == 0 {
		return nil, fmt.Errorf("no stage in %s has deploy: %s, so name one with -stage", cfg.File, name)
	}
	return stages, nil
}

// quoted is the start of what an adapter said.
func quoted(said []byte) string {
	const most = 200
	s := strings.Join(strings.Fields(string(said)), " ")
	if s == "" {
		return "nothing"
	}
	if len(s) > most {
		s = strings.ToValidUTF8(s[:most], "") + "…"
	}
	return s
}
