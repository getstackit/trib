// Command formal checks protocol models with TLC and replays traces in both directions.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	java   = "java@temurin-21.0.11+10.0.LTS"
	url    = "https://github.com/tlaplus/tlaplus/releases/download/v1.8.0/tla2tools.jar"
	digest = "31fe0a81bb10c68f42b1a3fbfb9b3134122e866bfe6191869291b4d41a55191c"
)

type runner struct{ java, jar string }

var errWrongChecksum = errors.New("wrong TLC checksum")

func install(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		client := http.Client{Timeout: time.Minute}
		response, err := client.Get(url)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return errors.New(response.Status)
		}
		tmp, err := os.CreateTemp(filepath.Dir(path), "download-")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		h := sha256.New()
		_, err = io.Copy(io.MultiWriter(tmp, h), response.Body)
		closeErr := tmp.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != digest {
			return errWrongChecksum
		}
		return os.Rename(tmp.Name(), path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return fmt.Errorf("%w in %s", errWrongChecksum, path)
	}
	return nil
}

func tools() (runner, error) {
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return runner{}, err
		}
		cache = filepath.Join(home, ".cache")
	}
	dir, err := filepath.Abs(filepath.Join(cache, "trib/formal"))
	if err != nil {
		return runner{}, err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return runner{}, err
	}
	jar := filepath.Join(dir, digest+".jar")
	if err := install(jar); err != nil {
		return runner{}, err
	}
	home, err := exec.Command("mise", "where", java).Output()
	if err != nil {
		// Only now, since it goes online even for a version linked by script/cloud-setup.
		cmd := exec.Command("mise", "install", "--quiet", java)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return runner{}, err
		}
		home, err = exec.Command("mise", "where", java).Output()
	}
	return runner{filepath.Join(strings.TrimSpace(string(home)), "bin/java"), jar}, err
}

type mutation struct{ fault, invariant string }

func mutations(model string) ([]mutation, error) {
	data, err := os.ReadFile("formal/" + model + ".mutations")
	if err != nil {
		return nil, err
	}
	var cases []mutation
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		if len(f) != 2 {
			return nil, fmt.Errorf("invalid mutation: %s", line)
		}
		cases = append(cases, mutation{f[0], f[1]})
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("no mutations for %s", model)
	}
	return cases, nil
}

func testPackage(model string) string {
	if model == "Resize" {
		return "./adapters/trib-deploy-railway"
	}
	return "./internal/engine"
}

func replayCommand(model string, cases []schedule) string {
	data, _ := json.Marshal(cases)
	fmt.Printf("go test %s -count=1 -run '^Test%sCounterexamples$' -sim.%s '%s'\n", testPackage(model), model, strings.ToLower(model), strings.ReplaceAll(string(data), "'", "'\\''"))
	return string(data)
}

func (r runner) check(dir, model string, m mutation, dump, quiet bool) (schedule, error) {
	args := []string{"-Xmx768m", "-XX:+UseParallelGC", "-cp", r.jar, "tlc2.TLC", "-workers", "1", "-fp", "0", "-seed", "1"}
	if dump {
		args = append(args, "-dumpTrace", "json", "error.json")
	}
	cmd := exec.Command(r.java, append(args, model)...)
	cmd.Dir = dir
	start := time.Now()
	data, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		return schedule{}, err
	}
	out := string(data)
	violation := func(name string) bool {
		return cmd.ProcessState.ExitCode() == 12 && strings.Contains(out, "Invariant "+name+" is violated.")
	}
	ok := err == nil && strings.Contains(out, "No error has been found")
	if m.invariant != "" {
		ok = violation(m.invariant)
	}
	if !ok || (!quiet && m.invariant != "" && m.invariant != "Unmatched" && m.invariant != "Allowed") {
		fmt.Print(out)
	} else {
		for line := range strings.Lines(out) {
			if strings.Contains(line, "distinct states found") && !strings.HasPrefix(line, "Progress") {
				fmt.Print(line)
			}
		}
	}
	fmt.Printf("%.2fs\n", time.Since(start).Seconds())
	var s schedule
	if dump && cmd.ProcessState.ExitCode() == 12 {
		cases, err := mutations(model)
		if err != nil {
			return s, err
		}
		for _, c := range cases {
			if ok && c.fault != m.fault || !violation(c.invariant) {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, "error.json"))
			if err != nil {
				return s, err
			}
			edges, err := linearEdges(raw)
			if err != nil {
				return s, err
			}
			s, err = project(model, c.fault, c.invariant, edges)
			if err != nil {
				return s, fmt.Errorf("cannot replay %s in Go: %w", model, err)
			}
			if !quiet || !ok {
				replayCommand(model, []schedule{s})
			}
			break
		}
	}
	if !ok {
		if m.invariant != "" {
			return s, fmt.Errorf("%s failed, expected a violation of %s", model, m.invariant)
		}
		return s, fmt.Errorf("%s failed", model)
	}
	return s, nil
}

func copyTo(src, dir string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, filepath.Base(src)), data, 0600)
}

func (r runner) run(model, stage string, m mutation, quiet bool) (schedule, error) {
	fmt.Println(model, stage, m.fault)
	dir, err := os.MkdirTemp("", "tlc-")
	if err != nil {
		return schedule{}, err
	}
	defer os.RemoveAll(dir)
	if err := copyTo("formal/"+model+".tla", dir); err != nil {
		return schedule{}, err
	}
	var config strings.Builder
	for _, suffix := range []string{"cfg", stage} {
		data, err := os.ReadFile("formal/" + model + "." + suffix)
		if err != nil {
			return schedule{}, err
		}
		config.Write(data)
	}
	fmt.Fprintf(&config, "CONSTANT Fault = %q\n", m.fault)
	if m.fault == "witness" {
		config.WriteString("INVARIANT NoSuccessYet\n")
	}
	if err := os.WriteFile(filepath.Join(dir, model+".cfg"), []byte(config.String()), 0600); err != nil {
		return schedule{}, err
	}
	return r.check(dir, model, m, stage == "fast", quiet)
}

type options struct {
	model, stage             string
	examples, counter, trace bool
	seed                     uint64
}

func parse(models []string) options {
	var o options
	flag.StringVar(&o.stage, "stage", "fast", "fast, soak or nightly")
	flag.BoolVar(&o.examples, "examples", false, "show success and regression traces")
	flag.BoolVar(&o.counter, "counterexamples", false, "replay fast TLC counterexamples in Go")
	flag.BoolVar(&o.trace, "trace", false, "match Go traces against the protocol models")
	flag.Uint64Var(&o.seed, "seed", 0, "one two-client trace schedule")
	flag.Usage = func() { fmt.Fprintln(os.Stderr, "usage: script/formal [MODEL] [flags]", models); flag.PrintDefaults() }
	args := os.Args[1:]
	// Accept the model before or after flags.
	for i, arg := range args {
		if slices.Contains(models, arg) {
			o.model = arg
			args = slices.Delete(args, i, i+1)
			break
		}
	}
	flag.CommandLine.Parse(args)
	invalid := func(message string) { fmt.Fprintln(os.Stderr, message); flag.Usage(); os.Exit(2) }
	if flag.NArg() > 0 || !slices.Contains([]string{"fast", "soak", "nightly"}, o.stage) {
		invalid("unexpected model or stage")
	}
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "seed" && (o.seed == 0 || !o.trace || o.stage == "nightly" || o.model != "") {
			invalid("use a positive seed with --trace alone and without --stage nightly")
		}
	})
	if o.counter && (o.examples || o.trace || o.stage != "fast") {
		invalid("use --counterexamples alone or with one model")
	}
	if o.trace && (o.examples || o.model != "" && !slices.ContainsFunc(protocols, func(p protocol) bool { return p.model == o.model })) {
		invalid("use --trace alone, with Deployment, Resize, Rollout, Quarantine or --seed")
	}
	return o
}

func (r runner) execute(o options, models []string) error {
	if o.model != "" {
		models = []string{o.model}
	}
	if o.trace || o.counter {
		dir, err := os.MkdirTemp("", "replay-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if err := r.simulate(dir, o, models); err != nil {
			return err
		}
		if o.trace {
			return r.replay(dir, o)
		}
		return nil
	}
	for _, model := range models {
		cases := []mutation{{"none", ""}}
		if o.examples {
			faults, err := mutations(model)
			if err != nil {
				return err
			}
			cases = append([]mutation{{"witness", "NoSuccessYet"}}, faults...)
		}
		for _, c := range cases {
			if _, err := r.run(model, o.stage, c, false); err != nil {
				return err
			}
		}
	}
	return nil
}

type protocol struct {
	model, test, flag string
	verify            func(runner, string) error
}

var protocols = []protocol{
	{"Resize", "ResizeTrace", "resizeTrace", runner.resize},
	{"Deployment", "SimulationDeploymentTrace", "deployTrace", runner.deployment},
	{"Rollout", "RolloutTrace", "rolloutTrace", runner.rollout},
	{"Quarantine", "SimulationQuarantineTrace", "quarantineTrace", runner.quarantine},
}

func (r runner) simulate(dir string, o options, models []string) error {
	type suite struct{ tests, flags []string }
	engine := &suite{}
	suites := map[string]*suite{"./internal/engine": engine}
	forModel := func(model string) *suite {
		pkg := testPackage(model)
		if suites[pkg] == nil {
			suites[pkg] = &suite{}
		}
		return suites[pkg]
	}
	if o.trace {
		if o.model == "" {
			engine.tests = append(engine.tests, "SimulationLandingTrace")
			engine.flags = append(engine.flags, "-sim.trace", filepath.Join(dir, "landing.json"))
		}
		for _, p := range protocols {
			if o.seed == 0 && (o.model == "" || o.model == p.model) {
				s := forModel(p.model)
				s.tests = append(s.tests, p.test)
				s.flags = append(s.flags, "-sim."+p.flag, filepath.Join(dir, strings.ToLower(p.model)+".json"))
			}
		}
		if o.seed != 0 {
			engine.flags = append(engine.flags, "-sim.seed", strconv.FormatUint(o.seed, 10))
		}
		if o.stage == "nightly" {
			engine.flags = append(engine.flags, "-sim.traceNightly")
		}
	}
	if o.counter || o.model == "" && o.seed == 0 {
		for _, model := range models {
			faults, err := mutations(model)
			if err != nil {
				return err
			}
			var schedules []schedule
			for _, m := range faults {
				s, err := r.run(model, "fast", m, true)
				if err != nil {
					return err
				}
				if s.Fault == "" {
					return fmt.Errorf("missing %s counterexample", model)
				}
				schedules = append(schedules, s)
			}
			s := forModel(model)
			s.tests = append(s.tests, model+"Counterexamples")
			s.flags = append(s.flags, "-sim."+strings.ToLower(model), replayCommand(model, schedules))
		}
	}
	for pkg, s := range suites {
		if len(s.tests) == 0 {
			continue
		}
		args := []string{"go", "test", "-vet=off", pkg, "-count=1", "-run", "^Test(" + strings.Join(s.tests, "|") + ")$"}
		if pkg == "./internal/engine" {
			args = append([]string{"script/with-engine", "tests"}, args...)
		}
		cmd := exec.Command(args[0], append(args[1:], s.flags...)...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	files, _ := filepath.Glob("formal/*.tla")
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "missing formal models")
		os.Exit(1)
	}
	var models []string
	for _, file := range files {
		models = append(models, strings.TrimSuffix(filepath.Base(file), ".tla"))
	}
	o := parse(models)
	r, err := tools()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, errWrongChecksum) {
			os.Exit(1)
		}
		os.Exit(75) // TRIB retries unavailable tools.
	}
	if err := r.execute(o, models); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
