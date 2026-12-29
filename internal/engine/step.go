package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	cfg "github.com/getstackit/trib/internal/config"
)

// secretPrefix begins the variables that a machine has for steps. A step that names KEY in its
// secrets gets TRIB_SECRET_KEY as KEY, and nothing else gets it.
const secretPrefix = "TRIB_SECRET_"

const (
	// givesVariable has the file where a step leaves values for others.
	givesVariable = "TRIB_GIVES"
	mostGiven     = 16 << 10
)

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

func secretEnv(job StepJob) (env resolvedSecrets, err error) {
	for _, name := range job.Secrets {
		value := os.Getenv(secretPrefix + name)
		if value == "" {
			return nil, fmt.Errorf("%s needs %s, and this machine has no %s%s", job.Check, name, secretPrefix, name)
		}
		env = append(env, name+"="+value)
	}
	return env, nil
}

// A project without steps can have an ordinary stage called release.
// Workers serving several projects must distinguish it from a step.
func (o Offer) releaseOnly() bool {
	return len(o.Take) == 1 && o.Take[cfg.ReleaseKind] > 0
}

// trusted says whether a worker may have a job. An older one would run a step that failed again.
func (o Offer) trusted(job Job) bool {
	step, ok := job.step()
	if o.releaseOnly() && (!ok || job.Kind != cfg.ReleaseKind) {
		return false
	}
	return !ok || o.Steps && !slices.ContainsFunc(step.Secrets, func(name string) bool { return !slices.Contains(o.Secrets, name) })
}

// readGiven reads what a step left in its file, as lines of name=value.
func (m *mask) readGiven(path string, job StepJob) (map[string]string, error) {
	if len(job.Gives) == 0 {
		return nil, nil
	}
	// The step could have put a link there to something that only trib may read.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, gaveAll(nil, job.Gives)
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, mostGiven+1))
	if err != nil {
		return nil, err
	}
	if len(data) > mostGiven {
		return nil, fmt.Errorf("it left more than %d KB in $%s, which is for short values such as a version", mostGiven>>10, givesVariable)
	}
	given := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && slices.Contains(job.Gives, name) {
			given[name] = strings.ToValidUTF8(value, "?")
		}
	}
	for name, value := range given {
		for _, secret := range m.secrets {
			if strings.Contains(value, string(secret)) {
				return nil, fmt.Errorf("it gives a secret as %s, and everybody who can read the repository would see that", name)
			}
		}
	}
	return given, gaveAll(given, job.Gives)
}

func gaveAll(given map[string]string, names []string) error {
	for _, name := range names {
		if given[name] == "" {
			return fmt.Errorf("it ended well, but left no %s in $%s", name, givesVariable)
		}
	}
	return nil
}

func wants(j Job) string {
	job, _ := j.step()
	if len(job.Secrets) == 0 {
		return ""
	}
	return " and has " + strings.Join(job.Secrets, ", ")
}

// mask keeps secrets out of what a step prints. It passes on whole lines, so that a secret
// can't get through in two halves.
type mask struct {
	out     io.Writer
	secrets [][]byte // the longest first, since one can be part of another
	held    []byte
}

func (env resolvedSecrets) mask(out io.Writer) *mask {
	m := &mask{out: out}
	for _, pair := range env {
		_, value, _ := strings.Cut(pair, "=")
		// A key can have several lines, and a program may print only one of them.
		for line := range strings.Lines(value) {
			if line = strings.TrimSpace(line); line != "" {
				m.secrets = append(m.secrets, []byte(line))
			}
		}
	}
	slices.SortFunc(m.secrets, func(a, b []byte) int { return len(b) - len(a) })
	return m
}

func (m *mask) Write(p []byte) (int, error) {
	const most = 64 << 10 // of a line
	m.held = append(m.held, p...)
	whole := bytes.LastIndexByte(m.held, '\n') + 1
	if whole == 0 && len(m.held) > most {
		m.hide()
		whole = len(m.held)
		if len(m.secrets) > 0 {
			whole = max(0, whole-len(m.secrets[0]))
		}
	}
	return len(p), m.pass(whole)
}

func (m *mask) flush() error { return m.pass(len(m.held)) }

func (m *mask) hide() {
	for _, secret := range m.secrets {
		m.held = bytes.ReplaceAll(m.held, secret, []byte("***"))
	}
}

func (m *mask) pass(n int) error {
	if n == 0 {
		return nil
	}
	rest := bytes.Clone(m.held[n:])
	m.held = m.held[:n]
	m.hide()
	_, err := m.out.Write(m.held)
	m.held = rest
	return err
}

// stepFailed is what a step that ended badly said last.
type stepFailed struct{ said string }

func (e *stepFailed) Error() string {
	if e.said == "" {
		return "it failed, and printed nothing"
	}
	return "it failed: " + e.said
}

// runStep runs a step once. An error that is Untold says that it isn't done yet, and any other
// that it failed, or that nobody can tell. say hears what it waits for, and nothing once it runs.
func (t *Trib) runStep(ctx context.Context, name string, step cfg.Step, commit string, vars []string, given map[string]string, say func(string)) (map[string]string, error) {
	given, output, err := t.tryStep(ctx, name, step, commit, vars, given, false, say)
	fmt.Fprintf(t.out, "  step  %-12s on %s: %s\n", name, short(commit), stepEnd(err))
	if err != nil && output.all.Len() > 0 {
		fmt.Fprintf(t.out, "%s\n", strings.TrimRight(tail(output.all.String()), "\n"))
	}
	return given, err
}

// stepOutput is what a step printed.
type stepOutput struct {
	all  bytes.Buffer
	said lastWords
}

// tryStep is runStep without telling anybody. asks says that it only answers a question.
func (t *Trib) tryStep(ctx context.Context, name string, step cfg.Step, commit string, vars []string, given map[string]string, asks bool, say func(string)) (map[string]string, *stepOutput, error) {
	output := &stepOutput{}
	out := io.MultiWriter(&output.all, &output.said)
	for variable, value := range step.Given(given) {
		vars = append(vars, variable+"="+value)
	}
	job := StepJob{Check: CheckName(name), Secrets: step.Secrets, Gives: step.Gives}
	var res Result
	var err error
	switch command := step.StepCommand.(type) {
	case cfg.ServerProgram:
		res, err = t.stepHere(ctx, job, command, vars, out)
	case cfg.WorkerCommand:
		res, err = t.stepOnWorker(ctx, job, command, commit, vars, out, asks, say)
	default:
		err = fmt.Errorf("step %s has no command", name)
	}
	if err == nil && !res.Passed() {
		err = &stepFailed{output.said.String()}
	}
	if err == nil {
		err = gaveAll(res.Given, step.Gives) // an older worker doesn't know that it has to
	}
	return res.Given, output, err
}

func stepEnd(err error) string {
	switch {
	case err == nil:
		return "done"
	case untold(err) != nil:
		return "not done yet"
	}
	return err.Error()
}

func (t *Trib) stepOnWorker(ctx context.Context, job StepJob, step cfg.WorkerCommand, commit string, vars []string, out io.Writer, asks bool, say func(string)) (Result, error) {
	with := cfg.Params{}
	for _, kv := range vars {
		name, value, _ := strings.Cut(kv, "=")
		with[name] = value
	}
	command := step.Input()
	script := cfg.Check{Run: command.Script(), With: with}.Script()
	in, err := t.checkInput(plannedCheck{name: string(job.Check), Run: script, Mise: command.Mise, Files: command.Files}, commit, true)
	if err != nil {
		return Result{}, err
	}
	job.Command, job.Commit, job.Kind = script, in.commit, cfg.ReleaseKind
	job.Rank, job.Urgent, job.Asks, job.Waits = 1, true, asks, say
	job.Turn = func(turn Turn) {
		if turn.Running {
			say("")
		}
	}
	if t.makers.backend != nil {
		return t.makers.backend.Run(ctx, job.scheduled(), out)
	}
	return t.backend.Run(ctx, job.scheduled(), out)
}

// stepHere runs an installed program on this machine. Unlike an adapter it gets only the
// secrets that it names.
func (t *Trib) stepHere(ctx context.Context, job StepJob, step cfg.ServerProgram, vars []string, out io.Writer) (res Result, err error) {
	secrets, err := secretEnv(job)
	if err != nil {
		return res, err
	}
	dir, err := os.MkdirTemp("", "trib-step-")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(dir)
	gives := filepath.Join(dir, "gives")
	hide := secrets.mask(out)
	cmd := (&Local{}).command(ctx, t.repo.Dir, hide, step.Program())
	cmd.Env = append(cmd.Env, vars...)
	for name, value := range step.Params() {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	cmd.Env = append(append(cmd.Env, secrets...), givesVariable+"="+gives)
	_, _, err = finish(ctx, cmd)
	hide.flush()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == untoldStatus:
		return res, &Untold{Checks: []string{string(job.Check)}}
	case exit != nil:
		return res, nil
	case errors.Is(err, exec.ErrNotFound):
		return res, fmt.Errorf("%s %w", step.Program(), errNotInstalled)
	}
	if err != nil {
		return res, err
	}
	res.outcome = jobPassed
	res.Given, err = hide.readGiven(gives, job)
	return res, err
}
