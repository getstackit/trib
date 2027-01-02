// Command formal checks protocol models with TLX or TLC and replays traces in both directions.
package main

import (
	"bytes"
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
	tlx    = "github:tlaplus-x/tlx@0.4.1"
	java   = "java@temurin-21.0.11+10.0.LTS"
	url    = "https://github.com/tlaplus/tlaplus/releases/download/v1.8.0/tla2tools.jar"
	digest = "31fe0a81bb10c68f42b1a3fbfb9b3134122e866bfe6191869291b4d41a55191c"
)

type runner struct{ bin, jar string }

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

func installTLC() (string, error) {
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		cache = filepath.Join(home, ".cache")
	}
	dir, err := filepath.Abs(filepath.Join(cache, "trib/formal"))
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	jar := filepath.Join(dir, digest+".jar")
	if err := install(jar); err != nil {
		return "", err
	}
	return jar, nil
}

func tools(checker string) (runner, error) {
	tool, bin := tlx, "tlx"
	var jar string
	if checker == "tlc" {
		tool, bin = java, "bin/java"
		var err error
		jar, err = installTLC()
		if err != nil {
			return runner{}, err
		}
	}
	home, err := exec.Command("mise", "where", tool).Output()
	if err != nil {
		// Only install on a cache miss, since mise install can go online.
		cmd := exec.Command("mise", "install", "--quiet", tool)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return runner{}, err
		}
		home, err = exec.Command("mise", "where", tool).Output()
	}
	return runner{filepath.Join(strings.TrimSpace(string(home)), bin), jar}, err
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
	cfg, err := os.ReadFile("formal/" + model + ".cfg")
	if err != nil {
		return nil, err
	}
	if err := coverage(string(cfg), cases); err != nil {
		return nil, fmt.Errorf("%s: %w", model, err)
	}
	return cases, nil
}

func testPackage(model string) string {
	if model == "Depot" {
		return "./internal/depot"
	}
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

func (r runner) command(model string, dump bool) *exec.Cmd {
	args := []string{"-workers", "1", "-seed", "1"}
	if dump {
		args = append(args, "-dumpTrace", "json", "error.json")
	}
	if r.jar != "" {
		javaArgs := []string{"-Xmx768m", "-XX:+UseParallelGC", "-cp", r.jar, "tlc2.TLC", "-fp", "0"}
		args = append(args, model)
		return exec.Command(r.bin, append(javaArgs, args...)...)
	}
	// Keep state counts and shortest counterexamples comparable with TLC.
	tlxArgs := []string{"check", model + ".tla", "-tlc", "-maxmem", "768"}
	return exec.Command(r.bin, append(tlxArgs, args...)...)
}

func (r runner) check(dir, model string, m mutation, dump, quiet bool) (schedule, error) {
	cmd := r.command(model, dump)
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
	dir, err := os.MkdirTemp("", "formal-")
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
	fault := m.fault
	if fault == "witness" {
		// Reach the goal with exactly the same guards as the safety run.
		fault = "none"
		config.WriteString("INVARIANT NoSuccessYet\n")
	}
	fmt.Fprintf(&config, "CONSTANT Fault = %q\n", fault)
	if err := os.WriteFile(filepath.Join(dir, model+".cfg"), []byte(config.String()), 0600); err != nil {
		return schedule{}, err
	}
	return r.check(dir, model, m, stage == "fast", quiet)
}

type options struct {
	model, stage, checker    string
	examples, counter, trace bool
	seed                     uint64
}

func parse(models []string) options {
	var o options
	flag.StringVar(&o.checker, "checker", "tlx", "tlx or tlc (reference)")
	flag.StringVar(&o.stage, "stage", "fast", "fast, soak or nightly")
	flag.BoolVar(&o.examples, "examples", false, "show success and regression traces")
	flag.BoolVar(&o.counter, "counterexamples", false, "replay fast counterexamples in Go")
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
	if o.checker != "tlx" && o.checker != "tlc" {
		invalid("unexpected checker")
	}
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
		invalid("use --trace alone, with Continuity, Depot, Deployment, Publication, Resize, Rollout, Quarantine or --seed")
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
		if o.examples || o.stage == "fast" {
			faults, err := mutations(model)
			if err != nil {
				return err
			}
			witness := mutation{"witness", "NoSuccessYet"}
			if o.examples {
				cases = append([]mutation{witness}, faults...)
			} else {
				cases = append(cases, witness)
			}
		}
		for _, c := range cases {
			if _, err := r.run(model, o.stage, c, !o.examples); err != nil {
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
	{"Continuity", "ContinuityTrace", "continuityTrace", runner.continuity},
	{"Depot", "DepotTrace", "depotTrace", runner.depot},
	{"Publication", "PublicationTrace", "publicationTrace", runner.publication},
	{"Resize", "ResizeTrace", "resizeTrace", runner.resize},
	{"Deployment", "SimulationDeploymentTrace", "deployTrace", runner.deployment},
	{"Rollout", "RolloutTrace", "rolloutTrace", runner.rollout},
	{"Quarantine", "SimulationQuarantineTrace", "quarantineTrace", runner.quarantine},
}

func (r runner) simulate(dir string, o options, models []string) error {
	type suite struct{ tests, flags, replays []string }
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
			engine.tests = append(engine.tests, "SimulationLandingTrace", "PartitionedWatcher")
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
				if s.Fault != m.fault {
					return fmt.Errorf("expected %s counterexample %s, got %q", model, m.fault, s.Fault)
				}
				schedules = append(schedules, s)
			}
			s := forModel(model)
			s.tests = append(s.tests, model+"Counterexamples")
			for _, c := range schedules {
				s.replays = append(s.replays, model+"Counterexamples/"+c.Fault)
			}
			s.flags = append(s.flags, "-sim."+strings.ToLower(model), replayCommand(model, schedules))
		}
	}
	for pkg, s := range suites {
		if len(s.tests) == 0 {
			continue
		}
		args := []string{"go", "test", "-json", "-vet=off", pkg, "-count=1", "-run", "^Test(" + strings.Join(s.tests, "|") + ")$"}
		if pkg == "./internal/engine" {
			args = append([]string{"script/with-engine", "tests"}, args...)
		}
		cmd := exec.Command(args[0], append(args[1:], s.flags...)...)
		cmd.Stderr = os.Stderr
		data, runErr := cmd.Output()
		if err := checkReplays(bytes.NewReader(data), append(s.tests, s.replays...), runErr); err != nil {
			return fmt.Errorf("%s: %w", pkg, err)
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
	fmt.Println("Model checker:", o.checker)
	r, err := tools(o.checker)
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
