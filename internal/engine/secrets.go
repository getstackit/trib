package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	cfg "github.com/getstackit/trib/internal/config"
	"go.yaml.in/yaml/v3"
)

// SecretProjectVariable tells a hosted watcher which project's rules apply.
const SecretProjectVariable = "TRIB_SECRETS_PROJECT"

const secretFile = "TRIB_SECRETS_FILE"

// A nil policy keeps the original TRIB_SECRET_<name> convention. Even an
// empty configured policy is an allowlist, so it must never become nil.
type secretPolicy map[string]map[string]secretRule // project, then requested name

type secretRule struct {
	Checks   []string `yaml:"checks"`
	Stage    string   `yaml:"stage"`
	Provider string   `yaml:"provider"`
	Ref      string   `yaml:"ref"`
	Project  string   `yaml:"project"`
	Name     string   `yaml:"name"`
	Steps    []string `yaml:"steps"`
	Env      string   `yaml:"env"`
}

var secretKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func loadSecretPolicy() (secretPolicy, error) {
	path, set := os.LookupEnv(secretFile)
	if !set {
		return nil, nil
	}
	if !filepath.IsAbs(path) {
		return nil, errors.New(secretFile + " needs an absolute path")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open " + secretFile)
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	var rules []secretRule
	if d.Decode(&rules) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		// A parser error can quote private settings.
		return nil, errors.New(secretFile + " needs one list of secret rules")
	}
	policy := make(secretPolicy)
	for i, r := range rules {
		if r.Project != "" && !cfg.ValidName(r.Project) || r.Stage != "" && !cfg.ValidName(r.Stage) ||
			!secretKey.MatchString(r.Name) ||
			!r.validSource() || len(r.Steps)+len(r.Checks) == 0 ||
			slices.ContainsFunc(r.Checks, func(check string) bool { return !cfg.ValidName(check) }) ||
			slices.ContainsFunc(r.Steps, func(step string) bool { return !cfg.ValidName(step) }) {
			return nil, fmt.Errorf("invalid rule %d in %s", i+1, secretFile)
		}
		if policy[r.Project] == nil {
			policy[r.Project] = make(map[string]secretRule)
		}
		if _, exists := policy[r.Project][r.Name]; exists {
			return nil, fmt.Errorf("duplicate rule %d in %s", i+1, secretFile)
		}
		policy[r.Project][r.Name] = r
	}
	return policy, nil
}

func (p secretPolicy) names(project string) (names []string) {
	if p == nil {
		return secretNames()
	}
	for name, rule := range p[project] {
		if len(rule.Steps) > 0 && rule.available() {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (p secretPolicy) checkNames(project string) (names []string) {
	for name, rule := range p[project] {
		if len(rule.Checks) > 0 && rule.available() {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (p secretPolicy) hasStepSecrets() bool {
	for _, rules := range p {
		for _, r := range rules {
			if len(r.Steps) > 0 {
				return true
			}
		}
	}
	return false
}

func (j Job) secretNames() []string {
	if s, ok := j.step(); ok {
		return s.Secrets
	}
	c, _ := j.check()
	return c.Secrets
}

func (r secretRule) allows(j Job) bool {
	allowed, stage := r.Checks, string(j.Kind)
	if step, ok := j.step(); ok {
		allowed, stage = r.Steps, step.Stage
	}
	return (r.Stage == "" || r.Stage == stage) && slices.Contains(allowed, string(j.Check))
}

// A hosted watcher receives its project name from the host. A worker keeps its startup policy with the offer it made.
func secretEnv(ctx context.Context, job Job) (resolvedSecrets, error) {
	if len(job.secretNames()) == 0 {
		return nil, nil
	}
	p, err := loadSecretPolicy()
	if err != nil {
		return nil, err
	}
	return p.resolve(ctx, os.Getenv(SecretProjectVariable), job)
}

func (p secretPolicy) resolve(ctx context.Context, project string, job Job) (resolvedSecrets, error) {
	// Authorize the whole request before asking any provider to issue a credential.
	if p != nil || !job.isStep() {
		for _, name := range job.secretNames() {
			r, ok := p[project][name]
			if !ok || !r.allows(job) {
				return nil, fmt.Errorf("%s cannot use %s on this machine", job.Check, name)
			}
		}
	}
	var env resolvedSecrets
	for _, name := range job.secretNames() {
		r := secretRule{Env: name}
		if p != nil {
			r = p[project][name]
		}
		value := r.value(ctx)
		if value == "" {
			if p == nil {
				return nil, fmt.Errorf("%s needs %s, and this machine has no %s%s", job.Check, name, secretPrefix, name)
			}
			return nil, fmt.Errorf("%s needs %s, which is unavailable on this machine", job.Check, name)
		}
		env = append(env, name+"="+value)
	}
	return env, nil
}

func secretNames() (names []string) {
	for _, kv := range os.Environ() {
		if name, ok := strings.CutPrefix(kv, secretPrefix); ok {
			name, value, _ := strings.Cut(name, "=")
			if value == "" {
				continue
			}
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// resolvedSecrets lives only on the executor for one attempt. Use the exact
// same values for the process, output masking and checking what it gives back.
type resolvedSecrets []string
