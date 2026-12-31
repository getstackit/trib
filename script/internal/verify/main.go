// Command verify measures a trusted revision in isolation or reviews the
// resulting report against a promotion preview.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func main() {
	log.SetFlags(0)
	const usage = "usage: script/verify run|review DIRECTORY [flags]"
	if len(os.Args) < 2 {
		log.Fatal(usage)
	}
	command := os.Args[1]
	if command == "--help" || command == "-h" {
		fmt.Println(usage)
		return
	}
	flags := flag.NewFlagSet("script/verify "+command, flag.ExitOnError)
	flags.Usage = func() { fmt.Fprintln(os.Stderr, usage); flags.PrintDefaults() }
	var run func(string) error
	switch command {
	case "run":
		revision := flags.String("revision", "HEAD", "trusted local commit to execute")
		baseline := flags.String("git-baseline", "", "trusted local revision for the fixed Git comparison")
		duration := flags.Duration("duration", 10*time.Minute, "simulation time")
		today, _ := strconv.ParseUint(time.Now().UTC().Format("20060102")+"000", 10, 64)
		seed := flags.Uint64("seed", today, "first simulation seed")
		run = func(dir string) error { return measure(dir, *revision, *baseline, *duration, *seed) }
	case "review":
		stage := flags.String("stage", "production", "stage to preview")
		baseline := flags.String("baseline", "", "earlier report directory")
		run = func(dir string) error { return preview(dir, *baseline, *stage) }
	default:
		log.Fatal(usage)
	}
	dir, err := directory(flags, os.Args[2:])
	if err != nil {
		log.Fatal(err)
	}
	if err := run(dir); err != nil {
		log.Fatal(err)
	}
}

// Retain both argument orders used by the scripts and workflow.
func directory(flags *flag.FlagSet, args []string) (string, error) {
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if flags.NArg() == 0 || flags.Arg(0) == "" {
		return "", errors.New("expected a report directory")
	}
	dir := flags.Arg(0)
	if err := flags.Parse(flags.Args()[1:]); err != nil {
		return "", err
	}
	if flags.NArg() != 0 {
		return "", fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	return filepath.Abs(dir)
}

func capture(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func preview(dir, base, stage string) error {
	data, err := capture("script/trib", "promote", "-json", stage)
	if err != nil {
		return err
	}
	var p struct {
		From string
		To   struct{ SHA string }
	}
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		return err
	}
	var candidate report
	if err := readJSON(filepath.Join(dir, "report.json"), &candidate); err != nil {
		return err
	}
	var old *report
	if base != "" {
		old = new(report)
		if err := readJSON(filepath.Join(base, "report.json"), old); err != nil {
			return err
		}
	}
	return review(os.Stdout, stage, p.From, p.To.SHA, candidate, old)
}

type suite struct {
	src, out         string
	callers, records bool
}

// Older revisions can lack either of the optional simulation flags.
func withRevision(sha, out string, run func(suite) error) error {
	src, err := os.MkdirTemp("", "verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(src)
	archive := filepath.Join(src, "source.tar")
	if _, err := capture("git", "archive", "-o", archive, sha); err != nil {
		return err
	}
	if _, err := capture("tar", "-xf", archive, "-C", src); err != nil {
		return err
	}
	has := func(name, flag string) bool {
		data, _ := os.ReadFile(filepath.Join(src, "internal/engine", name))
		return strings.Contains(string(data), flag)
	}
	return run(suite{src, out, has("git_profile_test.go", "git.callers"), has("sim_test.go", "sim.report")})
}

func (s suite) test(name string, args ...string) (string, error) {
	path := filepath.Join(s.out, name+".log")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	cmd := exec.Command("go", append([]string{"test", "./internal/engine"}, args...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = s.src, f, f
	err = cmd.Run()
	closeErr := f.Close()
	if err != nil {
		return "", fmt.Errorf("see %s: %w", path, err)
	}
	if closeErr != nil {
		return "", closeErr
	}
	data, err := os.ReadFile(path)
	return string(data), err
}

func (s suite) fixed(name string) (*profile, error) {
	// Exercises filtering, quarantine and deployment without competing workers.
	const seed = 202612251002
	path := filepath.Join(s.out, name+".jsonl")
	log, err := s.test(name, "-run", "^TestSimulation$", "-count=1", "-v", "-sim.seed", strconv.FormatUint(seed, 10), "-sim.report", path, "-git.callers")
	if err != nil {
		return nil, err
	}
	p, err := gitCosts(log)
	if err != nil {
		return nil, err
	}
	var sample struct{ Counts map[string]int }
	if err := readJSON(path, &sample); err != nil {
		return nil, err
	}
	if len(sample.Counts) == 0 {
		return nil, errors.New("missing simulation counts")
	}
	p.Seed, p.Work = seed, map[string]int{}
	for k, v := range sample.Counts {
		if strings.HasPrefix(k, "event ") || k == "events" || k == "check runs" {
			p.Work[k] = v
		}
	}
	return p, nil
}

func (r *report) run(s suite) error {
	flags := []string{"-run", "^TestSimulation$", "-count=1", "-parallel=2", "-v", "-timeout=1h", "-sim.for", r.Duration, "-sim.from", strconv.FormatUint(r.Seed, 10)}
	if s.records {
		flags = append(flags, "-sim.report", filepath.Join(s.out, "seeds.jsonl"))
	}
	if s.callers {
		flags = append(flags, "-git.callers")
	}
	soak, err := s.test("soak", flags...)
	if err != nil {
		return err
	}
	for _, m := range regexp.MustCompile(`seed ([0-9]+) took `).FindAllStringSubmatch(soak, -1) {
		n, err := strconv.ParseUint(m[1], 10, 64)
		if err != nil {
			return err
		}
		r.Seeds = append(r.Seeds, n)
	}
	if len(r.Seeds) == 0 {
		return errors.New("no completed simulations")
	}
	slices.Sort(r.Seeds)
	if s.callers {
		if r.Soak, err = gitCosts(soak); err != nil {
			return err
		}
		if s.records {
			if r.Fixed, err = s.fixed("fixed"); err != nil {
				return err
			}
		}
	}
	bench, err := s.test("bench", "-run", "^$", "-bench", "^BenchmarkEvents$", "-benchmem", "-count=5", "-benchtime=250ms")
	if err != nil {
		return err
	}
	return r.samples(bench)
}

func (r *report) samples(bench string) error {
	r.Benchmarks = map[string][]float64{}
	for line := range strings.Lines(bench) {
		if strings.HasPrefix(line, "cpu:") {
			r.CPU = strings.TrimSpace(line)
		}
		f := strings.Fields(line)
		if len(f) < 4 || !strings.HasPrefix(f[0], "BenchmarkEvents/") || f[3] != "ns/op" {
			continue
		}
		n, err := strconv.ParseFloat(f[2], 64)
		if err != nil {
			return err
		}
		r.Benchmarks[f[0]] = append(r.Benchmarks[f[0]], n)
	}
	if len(r.Benchmarks) == 0 {
		return errors.New("no benchmarks")
	}
	for name, v := range r.Benchmarks {
		if len(v) != 5 {
			return fmt.Errorf("incomplete benchmark %s", name)
		}
	}
	return nil
}

func measure(dir, revision, base string, duration time.Duration, seed uint64) error {
	resolve := func(name string) (string, error) {
		return capture("git", "rev-parse", "--verify", "--end-of-options", name+"^{commit}")
	}
	sha, err := resolve(revision)
	if err != nil {
		return err
	}
	if base != "" {
		if base, err = resolve(base); err != nil {
			return err
		}
	}
	version, err := capture("go", "version")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0755); err != nil {
		return err
	}
	fmt.Printf("Verifying %s in a temporary copy. Logs in %s\n", sha, dir)
	r := report{Commit: sha, Go: version, Seed: seed, Duration: duration.String(), Started: time.Now().UTC().Format(time.RFC3339Nano)}
	if err := withRevision(sha, dir, r.run); err != nil {
		return err
	}
	if base != "" && r.Fixed != nil {
		err := withRevision(base, dir, func(s suite) error {
			if !s.callers || !s.records {
				fmt.Println("Baseline lacks Git profiling or simulation reports")
				return nil
			}
			p, err := s.fixed("baseline")
			if err != nil {
				return err
			}
			r.Baseline = &baseline{base, p}
			fmt.Println("Compared with", base)
			compareGit(os.Stdout, r.Fixed, p)
			return nil
		})
		if err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), append(data, '\n'), 0644); err != nil {
		return err
	}
	fmt.Printf("%d simulations passed, %d benchmarks recorded\n", len(r.Seeds), len(r.Benchmarks))
	return nil
}
