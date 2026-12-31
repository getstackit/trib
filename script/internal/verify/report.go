package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

type cost struct {
	Processes int           `json:"processes"`
	CPU       time.Duration `json:"cpu_ns"`
}
type profile struct {
	cost
	Commands map[string]cost `json:"commands"`
	Seed     uint64          `json:"seed,omitempty"`
	Work     map[string]int  `json:"work,omitempty"`
}
type baseline struct {
	Commit string   `json:"commit"`
	Fixed  *profile `json:"fixed_git"`
}
type report struct {
	Commit     string               `json:"commit"`
	Go         string               `json:"go"`
	CPU        string               `json:"cpu"`
	Seed       uint64               `json:"seed"`
	Duration   string               `json:"duration"`
	Started    string               `json:"started"`
	Seeds      []uint64             `json:"seeds"`
	Benchmarks map[string][]float64 `json:"ns_per_op"`
	Soak       *profile             `json:"soak_git,omitempty"`
	Fixed      *profile             `json:"fixed_git,omitempty"`
	Baseline   *baseline            `json:"git_baseline,omitempty"`
}

func gitCosts(log string) (*profile, error) {
	p := &profile{Commands: map[string]cost{}}
	for line := range strings.Lines(log) {
		if !strings.HasPrefix(line, "git.profile ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 5 {
			return nil, fmt.Errorf("invalid Git profile: %s", line)
		}
		runs, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, err
		}
		elapsed, err := time.ParseDuration(fields[2])
		if err != nil {
			return nil, err
		}
		c := p.Commands[fields[4]]
		c.Processes += runs
		c.CPU += elapsed
		p.Commands[fields[4]] = c
		p.Processes += runs
		p.CPU += elapsed
	}
	if len(p.Commands) == 0 {
		return nil, errors.New("missing Git process costs")
	}
	return p, nil
}

func compareGit(out io.Writer, current, old *profile) {
	if current == nil || old == nil {
		return
	}
	if current.Seed != old.Seed || !maps.Equal(current.Work, old.Work) {
		fmt.Fprintln(out, "Skipping Git comparison because the simulations did different work")
		return
	}
	show := func(label string, newValue, oldValue, limit float64) {
		if oldValue == 0 {
			return
		}
		delta := newValue/oldValue - 1
		warning := ""
		if delta >= limit {
			warning = " (possible regression)"
			if os.Getenv("GITHUB_ACTIONS") == "true" {
				fmt.Fprint(out, "::warning::")
			}
		}
		fmt.Fprintf(out, "Git %s %+.1f%%%s\n", label, 100*delta, warning)
	}
	show("processes", float64(current.Processes), float64(old.Processes), 0.05)
	show("CPU", float64(current.CPU), float64(old.CPU), 0.10)
}

func median(values []float64) float64 {
	v := slices.Sorted(slices.Values(values))
	return (v[(len(v)-1)/2] + v[len(v)/2]) / 2
}

func review(out io.Writer, stage, from, to string, candidate report, base *report) error {
	if candidate.Commit == "" || candidate.Commit != to {
		return errors.New("report does not match the promotion candidate")
	}
	fmt.Fprintf(out, "%s candidate %s passed %d simulations\nStarted %s. See soak.log for coverage.\n", stage, to, len(candidate.Seeds), candidate.Started)
	if base == nil {
		return nil
	}
	if base.Commit == "" || base.Commit != from {
		return errors.New("baseline does not match the running revision")
	}
	if base.CPU == "" || base.CPU != candidate.CPU || base.Go != candidate.Go {
		return errors.New("CPU or Go version differs")
	}
	compareGit(out, candidate.Fixed, base.Fixed)
	fmt.Fprintf(out, "Median time per operation compared with %s (advisory)\n", from)
	for _, name := range slices.Sorted(maps.Keys(candidate.Benchmarks)) {
		values, old := candidate.Benchmarks[name], base.Benchmarks[name]
		if len(old) == 0 {
			fmt.Fprintln(out, name, "no baseline")
			continue
		}
		if len(values) == 0 || median(old) == 0 {
			return fmt.Errorf("invalid benchmark %s", name)
		}
		fmt.Fprintf(out, "%s %+.1f%%\n", name, 100*(median(values)/median(old)-1))
	}
	return nil
}
