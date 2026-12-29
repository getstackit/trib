package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Step is something that a project does to the world outside its files, such as starting a
// deployment. A check asks about a commit, so trib may skip it, repeat it or run it from
// nothing. A step has an effect, so trib never runs it again by itself, and says so if it
// can't tell how it ended.
type Step struct {
	StepCommand
	RunsOn  string   `yaml:"runs_on"`
	Secrets []string // names of what only this step gets, from the machine that it runs on
	Gives   []string // names of the values that it leaves for others
	Needs   []string // steps that have to be done before it, once for all stages
	Limit   time.Duration
}

// StepCommand describes the input used for evidence and the names under
// which the command receives values from earlier steps.
type StepCommand interface {
	Input() Check
	Given(map[string]string) Params
	stepCommand()
}

// WorkerCommand excludes programs installed on the watcher.
type WorkerCommand interface {
	StepCommand
	workerCommand()
}

// RepositoryStep is a script or expanded mise command. Only this kind
// of step selects files from the repository.
type RepositoryStep struct {
	run         string
	mise, files []string
	with        Params
}

type installedProgram struct {
	name string
	with Params
}

type WorkerProgram struct{ installedProgram }
type ServerProgram struct{ installedProgram }

func (RepositoryStep) stepCommand()   {}
func (installedProgram) stepCommand() {}
func (RepositoryStep) workerCommand() {}
func (WorkerProgram) workerCommand()  {}

const (
	// ReleaseKind is what workers take to run steps. No stage can have that name then, or its
	// checks would go to the worker that somebody set apart for releases.
	ReleaseKind = "release"

	// installedParams goes in front of the parameters of an installed program. Whoever can
	// change trib.yaml could otherwise set PATH or LD_PRELOAD for it, and so run anything there.
	installedParams = "TRIB_WITH_"
)

func (s *Step) UnmarshalYAML(node *yaml.Node) error {
	var repo RepositoryStep
	var use, on string
	var selected bool
	if node.Kind != yaml.MappingNode {
		if err := node.Decode(&repo.run); err != nil {
			return err
		}
		s.StepCommand = repo
		return nil
	}
	commands := 0
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		var err error
		switch key.Value {
		case "run":
			commands++
			err = value.Decode(&repo.run)
		case "mise":
			commands++
			repo.mise, repo.run, err = decodeMise(resolve(value))
		case "use":
			commands++
			err = value.Decode(&use)
		case "runs_on":
			selected = true
			s.RunsOn, err = workerName(value)
		case "on":
			err = value.Decode(&on)
		case "files":
			if err = value.Decode(&repo.files); err == nil && len(repo.files) == 0 {
				err = fmt.Errorf("line %d: files is empty; leave it out if the step needs all of them", key.Line)
			}
		case "with":
			err = value.Decode(&repo.with)
		case "secrets":
			err = value.Decode(&s.Secrets)
		case "gives":
			err = value.Decode(&s.Gives)
		case "needs":
			err = value.Decode(&s.Needs)
		case "limit":
			if err = value.Decode(&s.Limit); err == nil && s.Limit <= 0 {
				err = fmt.Errorf("line %d: limit is how long the step can take, such as 2h", key.Line)
			}
		default:
			err = fmt.Errorf("line %d: a step has no field %q", key.Line, key.Value)
		}
		if err != nil {
			return err
		}
	}
	if commands > 1 {
		return fmt.Errorf("line %d: specify only one of run, mise and use per step", node.Line)
	}
	switch {
	case selected && (use != "" || on != ""):
		return fmt.Errorf("line %d: runs_on selects a worker for run or mise, not an installed program", node.Line)
	case on != "" && on != "worker" && on != "server":
		return fmt.Errorf("line %d: can't run on %q: that has to be worker or server", node.Line, on)
	case use == "" && on == "server":
		return fmt.Errorf("line %d: can't run a command from the repository on the server, which can push and has every token; install a program there and name it with use", node.Line)
	case use == "":
		s.StepCommand = repo
	case !validName.MatchString(use):
		return fmt.Errorf("line %d: can't use %q: that must be a name of lowercase letters, digits, - or _", node.Line, use)
	case len(repo.files) > 0:
		return fmt.Errorf("line %d: can't have files for an installed program", node.Line)
	case on == "worker":
		s.StepCommand = WorkerProgram{name: use, with: repo.with}
	default:
		s.StepCommand = ServerProgram{name: use, with: repo.with}
	}
	return nil
}

func (s Step) validate() error {
	if s.StepCommand == nil || s.Input().Run == "" {
		return errors.New("needs a command to run, or the name of an installed program to use")
	}
	if s.RunsOn != "" && len(s.Gives) > 0 {
		return errors.New("cannot use gives on an on-demand worker")
	}
	for i, name := range s.Secrets {
		if !validVariable.MatchString(name) || slices.Contains(s.Secrets[:i], name) {
			return fmt.Errorf("can't have %q in its secrets: they are names of variables, without values, each once", name)
		}
	}
	for i, name := range s.Gives {
		if !validVariable.MatchString(name) || slices.Contains(s.Gives[:i], name) {
			return fmt.Errorf("can't give %q: gives lists names of values, each once", name)
		}
	}
	return validPatterns(s.Input().Files)
}

// Longest is how long the step can take, with all the times that it said that it isn't done yet.
func (s Step) Longest() time.Duration {
	if s.Limit > 0 {
		return s.Limit
	}
	return 30 * time.Minute
}

func (r RepositoryStep) Input() Check {
	return Check{Run: r.run, With: r.with, Mise: r.mise, Files: r.files}
}

func (RepositoryStep) Given(values map[string]string) Params { return values }

func (p installedProgram) Program() string { return "trib-step-" + p.name }
func (p installedProgram) Params() Params  { return p.Given(p.with) }

func (p installedProgram) Input() Check {
	return Check{Run: "exec " + p.Program(), With: p.Params()}
}

func (installedProgram) Given(values map[string]string) Params {
	named := Params{}
	for name, value := range values {
		named[installedParams+name] = value
	}
	return named
}

// Variable is what others get a value as that a step gives.
func Variable(step, name string) string { return strings.ReplaceAll(step, "-", "_") + "_" + name }

// Shared says whether other steps need a step. Then it runs once for all stages, and its answer
// is kept for as long as what it is about stays the same.
func (c *Config) Shared(name string) bool {
	for _, s := range c.Steps {
		if slices.Contains(s.Needs, name) {
			return true
		}
	}
	for _, check := range c.Checks {
		if slices.Contains(check.Needs, name) {
			return true
		}
	}
	return false
}

// InOrder puts what steps need in front of them, each once.
func (c *Config) InOrder(parts []string) (all []string) {
	var add func(name string)
	add = func(name string) {
		for _, need := range c.Steps[name].Needs {
			if !slices.Contains(all, need) {
				add(need)
			}
		}
		if !c.Shared(name) || !slices.Contains(all, name) {
			all = append(all, name)
		}
	}
	for _, name := range parts {
		add(name)
	}
	return all
}

// circle finds a step that needs itself, through others.
func (c *Config) circle(name string, through []string) error {
	if slices.Contains(through, name) {
		return fmt.Errorf("step %q needs itself: %s", name, strings.Join(append(through, name), " needs "))
	}
	for _, need := range c.Steps[name].Needs {
		if !c.IsStep(need) {
			return fmt.Errorf("step %q needs %q, which isn't a step", name, need)
		}
		if err := c.circle(need, append(slices.Clone(through), name)); err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) validSteps() error {
	givers := map[string]string{} // by variable
	for _, name := range slices.Sorted(maps.Keys(c.Steps)) {
		step := c.Steps[name]
		if !validName.MatchString(name) {
			return fmt.Errorf("step name %q must be lowercase letters, digits, - or _", name)
		}
		if err := step.validate(); err != nil {
			return fmt.Errorf("step %q %w", name, err)
		}
		if err := c.circle(name, nil); err != nil {
			return err
		}
		for _, value := range step.Gives {
			v := Variable(name, value)
			if other, taken := givers[v]; taken {
				return fmt.Errorf("steps %q and %q both give %s", other, name, v)
			}
			givers[v] = name
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.Checks)) {
		for _, need := range c.Checks[name].Needs {
			if !c.IsStep(need) {
				return fmt.Errorf("check %q needs %q, which isn't a step", name, need)
			}
		}
	}
	if len(c.Steps) > 0 && slices.ContainsFunc(c.Stages, func(s Stage) bool { return s.Name == ReleaseKind }) {
		return fmt.Errorf("no stage can be called %s, since that is what workers take to run steps", ReleaseKind)
	}
	return nil
}

// Names is a list that can also be written as its only item.
type Names []string

func (n *Names) UnmarshalYAML(node *yaml.Node) error {
	if resolve(node).Kind == yaml.SequenceNode {
		return node.Decode((*[]string)(n))
	}
	var one string
	if err := node.Decode(&one); err != nil || one == "" {
		return err
	}
	*n = Names{one}
	return nil
}

// Deploys says whether trib can put a commit in the stage's environment.
func (s Stage) Deploys() bool { return len(s.Deploy) > 0 }

// RollsOut says whether that takes steps, or several things in a row. Otherwise it is only an
// adapter.
func (c *Config) RollsOut(s Stage) bool {
	return len(s.Deploy) > 1 || len(s.Deploy) == 1 && c.IsStep(s.Deploy[0])
}

// AskedVariable is what a step gets an answer as that whoever promoted gave.
func AskedVariable(name string) string { return "TRIB_ASKED_" + name }

func (c *Config) validAsks(s Stage) error {
	if len(s.Asks) == 0 {
		return nil
	}
	for i, name := range s.Asks {
		if !validVariable.MatchString(name) || slices.Contains(s.Asks[:i], name) {
			return fmt.Errorf("can't ask for %q: asks lists names of values, each once", name)
		}
	}
	if s.Automatic {
		return errors.New("is automatic, so nobody is there to say what it asks for")
	}
	if !slices.ContainsFunc(s.Deploy, func(name string) bool { return !c.IsStep(name) || !c.Shared(name) }) {
		return errors.New("asks for something that nothing hears: only what is in its deploy does, and no step that others need")
	}
	return nil
}

func (c *Config) IsStep(name string) bool {
	_, ok := c.Steps[name]
	return ok
}

// AsksStep says whether a step, or the adapter that deploys, tells what the stage's environment runs. Otherwise it has an
// address that does.
func (s Stage) AsksStep() bool { return validName.MatchString(s.Environment) }

func (c *Config) validQuestion(s Stage) error {
	name := s.Environment
	step, ok := c.Steps[name]
	switch {
	case !ok && slices.Contains(s.Deploy, name):
		return nil // the adapter that deploys there knows
	case !ok:
		return fmt.Errorf("is %q, which is neither a URL, a step nor an adapter in its deploy", name)
	case len(step.Needs) > 0:
		return fmt.Errorf("is asked of step %q, which can't need others: it only says what runs there", name)
	case slices.Equal(step.Gives, []string{"commit"}):
		return nil
	}
	known := map[string]bool{}
	for _, part := range c.InOrder(s.Deploy) {
		for _, value := range c.Steps[part].Gives {
			known[Variable(part, value)] = true
		}
	}
	for _, value := range step.Gives {
		if !known[value] {
			return fmt.Errorf("is asked of step %q, which gives %q; that has to be commit, or else what a step that deploys there gives, such as package_version", name, value)
		}
	}
	if len(step.Gives) == 0 {
		return fmt.Errorf("is asked of step %q, which has to give the commit that runs there", name)
	}
	return nil
}
