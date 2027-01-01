package cli

import (
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/engine"
)

func TestCommandHelp(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, cmd := range commands {
		for _, args := range [][]string{{"help", cmd.name}, {cmd.name, "--help"}, {cmd.name, "-h"}} {
			var out strings.Builder
			if err := run(t.Context(), args, &out); err != nil {
				t.Fatalf("%v: %v", args, err)
			}
			if !strings.HasPrefix(out.String(), "  trib "+cmd.name+" ") || strings.Count(out.String(), "  trib ") != 1 {
				t.Errorf("%v: unexpected help %q", args, out.String())
			}
		}
	}
}

// doc/pages.py uses the gap between columns to put the flags and their descriptions in a table.
func TestHelpColumns(t *testing.T) {
	rows := regexp.MustCompile(`(?m)^ {2}(?: {4})?\S.*(?:\n {8,}\S.*)*`)
	for _, cmd := range commands {
		for _, row := range rows.FindAllString(cmd.usage(), -1) {
			if !strings.Contains(strings.TrimSpace(row), "  ") {
				t.Errorf("trib %s: separate the description from %q with two spaces or a line break", cmd.name, row)
			}
		}
	}
}

func TestCommandValidation(t *testing.T) {
	t.Chdir(t.TempDir())
	for args, want := range map[string]string{
		"agent":                            "agent install",
		"agent remove":                     "agent install",
		"land -local":                      "flag provided but not defined",
		"start -local title":               "flag provided but not defined",
		"releases -local -ref topic":       "stage",
		"watch -local -ref topic -land":    "needs a remote",
		"land --resume 1":                  "--stack",
		"watch -lookahead":                 "flag provided but not defined",
		"watch -ahead-min 0":               "-ahead-min",
		"watch -batch -1":                  "-batch",
		"watch -parallel":                  "flag provided but not defined",
		"watch -split-concurrency 0":       "-split-concurrency",
		"watch -split-concurrency 2":       "-land",
		"watch -ahead":                     "-workers",
		"watch -drain -1s":                 "-drain",
		"host -deploys shop":               "exact https://",
		"host -pages -share TRIB_ADAPTER_": "don't go with -pages",
		"host -workers :7338 -watch":       "doesn't go with -pages or -watch",

		"host -scale 0-4 -scale-with railway":                "-scale needs -workers or -watch",
		"host -workers :7338 -scale 0-0 -scale-with railway": "-scale needs the fewest",
		"host -watch -scale 0-0 -scale-with railway":         "-scale needs the fewest",

		"help unknown":                   "unknown command",
		"check -jobs 0":                  "-jobs",
		"run -jobs 0":                    "-jobs",
		"watch -jobs 0":                  "-jobs",
		"commit -wait -1s":               "-wait needs a nonnegative duration",
		"land -no-wait -wait 1s":         "-wait can't go with -no-wait",
		"promote -no-wait -wait 1s prod": "-wait can't go with -no-wait",
		"commit -jobs 0":                 "-jobs",
		"land --abort":                   "--stack",
		"watch -revert":                  "-land",
		"events -n -1":                   "-n",
		"promote":                        "stage",
		"releases":                       "stage",
		"releases -n 0 x":                "-n",
		"work -most -1":                  "-most",
		"drop extra":                     "unexpected argument",
		"adapter check":                  "forge github",
		"hook":                           "hook risk",
		"hook risk -queued robot":        "agent or person",
		"hook risk one two":              "one branch",
		"adapter check forge github -stage production": "only for deploy",
	} {
		var out strings.Builder
		if err := run(t.Context(), strings.Fields(args), &out); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want error containing %q", args, err, want)
		}
	}
}

func TestExitCode(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{
		{nil, 0}, {flag.ErrHelp, 0},
		{errors.Join(engine.ErrWaiting, engine.ErrReturned), 1},
		{engine.ErrChecksFailed, 1}, {engine.ErrReturned, 1}, {engine.ErrRefused, 1}, {engine.ErrAdapter, 1},
		{errors.New("unknown command"), 2},
		{engine.ErrWaiting, 3}, {engine.ErrChecking, 3}, {engine.ErrPromoting, 3},
	} {
		if got := exitCode(tc.err); got != tc.want {
			t.Errorf("exitCode(%v) = %d, want %d", tc.err, got, tc.want)
		}
		if tc.err != nil {
			if got := exitCode(fmt.Errorf("command: %w", tc.err)); got != tc.want {
				t.Errorf("wrapped %v: got %d, want %d", tc.err, got, tc.want)
			}
		}
	}
}

// Exercise the real parsers. --help stops them before opening a repository.
func TestDocumentedFlags(t *testing.T) {
	t.Chdir(t.TempDir())
	prefixes := map[string][]string{
		"agent": {"install"}, "hook": {"risk"}, "adapter": {"check forge github"},
		"depot": {"", "build"}, "profile": {"cpu"}, "tests": {"", "mute NAME", "unmute NAME"},
	}
	option := regexp.MustCompile(`(?:^|[ \[])-{1,2}([a-z][a-z0-9-]*)`)
	for _, cmd := range commands {
		registered := map[string]bool{}
		variants := prefixes[cmd.name]
		if variants == nil {
			variants = []string{""}
		}
		for _, prefix := range variants {
			flags := flag.NewFlagSet(cmd.name, flag.ContinueOnError)
			flags.Usage = func() {}
			args := append(strings.Fields(prefix), "--help")
			if err := cmd.run(t.Context(), flags, args); !errors.Is(err, flag.ErrHelp) {
				t.Fatalf("trib %s %s: %v", cmd.name, prefix, err)
			}
			flags.VisitAll(func(f *flag.Flag) {
				registered[f.Name] = true
			})
		}
		listed := map[string]bool{}
		for line := range strings.SplitSeq(cmd.usage(), "\n") {
			if strings.HasPrefix(line, "        ") {
				continue
			}
			left, _, _ := strings.Cut(strings.TrimSpace(line), "  ")
			left, _, _ = strings.Cut(left, "-- ") // host forwards the rest to watch
			for _, m := range option.FindAllStringSubmatch(left, -1) {
				listed[m[1]] = true
				if !registered[m[1]] {
					t.Errorf("trib %s documents unknown flag -%s", cmd.name, m[1])
				}
			}
		}
		for name := range registered {
			switch cmd.name + " " + name {
			case "commit worker", "watch hosted", "serve hosted", "serve hosted-forge":
				continue // internal
			}
			if !listed[name] {
				t.Errorf("trib %s: missing help for -%s", cmd.name, name)
			}
		}
	}
}
