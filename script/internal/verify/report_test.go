package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestReview(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	var old, current report
	for r, data := range map[*report]string{
		&old:     `{"commit":"a","cpu":"cpu","go":"go","ns_per_op":{"replay":[10,100,10]},"fixed_git":{"seed":3,"work":{"events":8},"processes":100,"cpu_ns":100}}`,
		&current: `{"commit":"b","cpu":"cpu","go":"go","ns_per_op":{"replay":[12,12,100]},"fixed_git":{"seed":3,"work":{"events":8},"processes":106,"cpu_ns":109}}`,
	} {
		if err := json.Unmarshal([]byte(data), r); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	check := func(from, to string) error {
		out.Reset()
		return review(&out, "production", from, to, current, &old)
	}
	if err := check("a", "b"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"replay +20.0%", "::warning::Git processes +6.0% (possible regression)", "Git CPU +9.0%\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
	current.Fixed.Work["events"]++
	if err := check("a", "b"); err != nil || !strings.Contains(out.String(), "Skipping Git comparison") || strings.Contains(out.String(), "regression") {
		t.Fatal(err, out.String())
	}
	if check("x", "b") == nil || check("a", "x") == nil {
		t.Fatal("accepted a different promotion")
	}
	old.CPU = "other"
	if check("a", "b") == nil {
		t.Fatal("accepted a different CPU")
	}
}

func TestGitCosts(t *testing.T) {
	p, err := gitCosts(`=== RUN TestSimulation
git.profile 2 1m0.25s Repo.fetch<-(*Trib).sync fetch
git.profile 1 700µs fixture fetch
git.profile 3 9.5ms Repo.tree rev-parse
git.profile 1 0s fixture add
git.profile 2 3ns fixture init
`)
	if err != nil || p.Processes != 9 || p.CPU != 60_260_200_003 || p.Commands["fetch"] != (cost{3, 60_250_700_000}) {
		t.Fatal(p, err)
	}
	for _, bad := range []string{"PASS", "git.profile 2 1ms? fixture fetch", "git.profile 3"} {
		if _, err := gitCosts(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestSamples(t *testing.T) {
	var r report
	line := "BenchmarkEvents/replay-2  15  52.5 ns/op\n"
	if r.samples(line) == nil {
		t.Fatal("accepted incomplete benchmarks")
	}
	if err := r.samples("cpu: test\n" + strings.Repeat(line, 5)); err != nil || r.CPU != "cpu: test" || len(r.Benchmarks["BenchmarkEvents/replay-2"]) != 5 {
		t.Fatal(r, err)
	}
}

func TestDirectory(t *testing.T) {
	for _, args := range [][]string{{"out", "--revision", "tip"}, {"--revision", "tip", "out"}, {"--help"}, {"out", "extra"}} {
		flags := flag.NewFlagSet("run", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		revision := flags.String("revision", "HEAD", "")
		dir, err := directory(flags, args)
		switch {
		case args[0] == "--help":
			if !errors.Is(err, flag.ErrHelp) {
				t.Fatal(err)
			}
		case len(args) == 2:
			if err == nil {
				t.Fatal("accepted extra argument")
			}
		case err != nil || filepath.Base(dir) != "out" || *revision != "tip":
			t.Fatal(dir, *revision, err)
		}
	}
}
