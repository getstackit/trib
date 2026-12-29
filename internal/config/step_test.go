package config

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	stepStages = "checks: {a: run}\nstages:\n  - {name: fast, checks: [a]}\n  - {name: qa, environment: 'https://qa.example/version', checks: [a], deploy: DEPLOY}\nsteps:\n"
	oneStep    = "  release: ops/release\n"
)

func withSteps(deploy, steps string) []byte {
	return []byte(strings.Replace(stepStages, "DEPLOY", deploy, 1) + steps)
}

func TestSteps(t *testing.T) {
	c, err := Parse(withSteps("[release, fly, purge]", oneStep+
		"  purge: {use: cdn, with: {PATH: /tmp, zone: eu}, secrets: [CDN_KEY], limit: 2h}\n"))
	if err != nil {
		t.Fatal(err)
	}
	qa, _ := c.Stage("qa")
	if !slices.Equal(qa.Deploy, []string{"release", "fly", "purge"}) || !c.RollsOut(qa) || c.IsStep("fly") {
		t.Errorf("%+v", qa)
	}
	s := c.Steps["release"]
	if _, ok := s.StepCommand.(RepositoryStep); !ok || s.Input().Script() != "ops/release" {
		t.Errorf("%+v", s)
	}
	purge := c.Steps["purge"]
	program, ok := purge.StepCommand.(ServerProgram)
	if !ok || purge.Limit != 2*time.Hour || program.Params()["TRIB_WITH_zone"] != "eu" {
		t.Errorf("%+v", purge)
	}
	if program.Params()["PATH"] != "" {
		t.Error("whoever changes trib.yaml can say where an installed program finds others")
	}

	// One name can stand alone, and is an adapter unless a step has it.
	for name, rolls := range map[string]bool{"release": true, "fly": false, "[fly]": false, "[fly, fly]": true} {
		c, err := Parse(withSteps(name, oneStep))
		if err != nil {
			t.Fatal(err)
		}
		if qa, _ := c.Stage("qa"); !qa.Deploys() || c.RollsOut(qa) != rolls {
			t.Errorf("%s: %+v", name, qa)
		}
	}
	if c, err := Parse(withSteps("[]", oneStep)); err != nil || c.Stages[1].Deploys() {
		t.Errorf("deploys with nothing: %v", err)
	}
}

func TestStepCommands(t *testing.T) {
	c, err := Parse(withSteps("[build, publish, purge]", `
  build: {mise: package, files: [src/**], with: {mode: fast}}
  publish: {use: upload, on: worker, with: {zone: eu}}
  purge: {use: cdn, on: server}
`))
	if err != nil {
		t.Fatal(err)
	}
	build, ok := c.Steps["build"].StepCommand.(RepositoryStep)
	if !ok || !slices.Equal(build.Input().Mise, []string{"package"}) || !slices.Equal(build.Input().Files, []string{"src/**"}) || build.Input().With["mode"] != "fast" {
		t.Fatalf("repository input: %+v", build)
	}
	publish, ok := c.Steps["publish"].StepCommand.(WorkerProgram)
	if !ok || publish.Input().Script() != "export TRIB_WITH_zone='eu'\nexec trib-step-upload" {
		t.Fatalf("worker input: %+v", publish)
	}
	purge := c.Steps["purge"].StepCommand
	if server, ok := purge.(ServerProgram); !ok || server.Program() != "trib-step-cdn" {
		t.Fatalf("server input: %+v", purge)
	}
	if _, ok := purge.(WorkerCommand); ok {
		t.Fatal("a server program can be sent to a worker")
	}
}

func TestStepsThatNeedOthers(t *testing.T) {
	c, err := Parse(withSteps("[release, check, release]", `
  base: {run: a, gives: [id]}
  package: {run: a, needs: [base], gives: [digest]}
  release: {run: a, needs: [package, base], gives: [url]}
  check: {use: check, needs: [package]}
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.InOrder(c.Stages[1].Deploy), " "); got != "base package release check release" {
		t.Error(got)
	}
	if !c.Shared("base") || c.Shared("release") {
		t.Error("the answer of what others need is what is kept")
	}
	given := map[string]string{Variable("http", "proxy"): "x"}
	if got := c.Steps["check"].Given(given); got["http_proxy"] != "" || got["TRIB_WITH_http_proxy"] != "x" {
		t.Errorf("an installed program gets %v", got)
	}
}

func TestStepsThatCannotBe(t *testing.T) {
	for steps, why := range map[string]string{
		"  release: {on: server, mise: package}\n":                           "can't run a command from the repository on the server",
		"  release: {on: server, run: ops/release}\n":                        "can't run a command from the repository on the server",
		"  release: {on: moon, use: release}\n":                              "worker or server",
		"  release: {run: a, use: b}\n":                                      "only one of",
		"  release: {secrets: [KEY]}\n":                                      "needs a command",
		"  release: {use: ../release}\n":                                     "can't use",
		"  release: {use: a, files: [b]}\n":                                  "can't have files",
		"  release: {run: a, files: []}\n":                                   "files is empty",
		"  release: {run: a, secrets: ['KEY=x']}\n":                          "names of variables",
		"  release: {run: a, secrets: [KEY, KEY]}\n":                         "each once",
		"  release: {run: a, limit: 0s}\n":                                   "how long the step can take",
		"  release: {run: a, tells: [digest]}\n":                             "no field",
		"  release: {run: a, gives: [a b]}\n":                                "gives lists names",
		"  release: {run: a, needs: [b]}\n":                                  "which isn't a step",
		"  release: {run: a, needs: [b]}\n  b: {run: b, needs: [release]}\n": "needs itself",
		"  a-b: {run: a, gives: [c]}\n  a_b: {run: b, gives: [c]}\n":         "both give a_b_c",
		"  Release It: a\n":                                                  "must be lowercase",
		oneStep + "optional: [steps]\n":                                      "must not go on without it",
	} {
		if _, err := Parse(withSteps("release", steps)); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", steps, err)
		}
	}
	if _, err := Parse([]byte("checks: {a: run}\nsteps: {x: run}\nstages: [{name: release, checks: [a]}]")); err == nil {
		t.Error("checks of a stage called release would run where the keys are")
	}
}

func TestAStepForTheEnvironment(t *testing.T) {
	const package1 = "  package: {run: a, gives: [version]}\n  release: {run: a, needs: [package]}\n"
	for steps, why := range map[string]string{
		"  release: {on: server, mise: package}\n":                              "can't run a command from the repository on the server",
		"  live: {run: a, gives: [commit]}\n":                                   "",
		package1 + "  live: {use: a, gives: [package_version]}\n":               "",
		"  other: {run: a}\n":                                                   "neither a URL, a step",
		"  live: a\n":                                                           "has to give the commit",
		package1 + "  live: {run: a, gives: [version]}\n":                       "such as package_version",
		package1 + "  live: {run: a, gives: [commit], needs: [package]}\n":      "can't need others",
		package1 + "  live: {run: a, gives: [commit, package_version]}\n":       "has to be commit, or else",
		"  live: {run: a, gives: [commit]}\n  agree: {run: a, needs: [live]}\n": "can't need one",
	} {
		file := strings.Replace(string(withSteps("release", steps)), "'https://qa.example/version'", "live, promotion: {required: [agree], advisory: [adapter]}", 1)
		if !strings.Contains(steps, "agree:") {
			file += "  agree: a\n"
		}
		_, err := Parse([]byte(file))
		if why == "" && err != nil || why != "" && (err == nil || !strings.Contains(err.Error(), why)) {
			t.Errorf("%s: %v", steps, err)
		}
	}
}

func TestChecksThatNeedSteps(t *testing.T) {
	const file = `checks: {a: run, installs: {run: b, needs: [package]}}
stages:
  - {name: fast, checks: [FIRST]}
  - {name: package, checks: [installs]}
  - {name: qa, environment: 'https://qa.example/version', checks: [a], deploy: package, hotfix: {checks: [HOTFIX]}}
hooks: {EVENT}
steps:
  package: {run: a, gives: [id]}
  tell: {run: a}
  wrap: {run: a, needs: [package]}
`
	with := func(first, hotfix, event string) (*Config, error) {
		return Parse([]byte(strings.NewReplacer("FIRST", first, "HOTFIX", hotfix, "EVENT", event).Replace(file)))
	}
	c, err := with("a", "fast", "broken: tell")
	if err != nil {
		t.Fatal(err)
	}
	needs, plain := c.Used(c.Stages[1], "installs"), c.Used(c.Stages[0], "a")
	if needs.Plan != c || plain.Plan != nil || !strings.Contains(needs.Command(), `needs ["package"]`) || needs.Equal(Check{Run: "b"}) {
		t.Errorf("%+v", needs)
	}
	delete(c.Steps, "wrap")
	if !c.Shared("package") {
		t.Error("what a check needs is made once too")
	}
	for why, try := range map[string][3]string{
		"only runs for what landed":             {"installs", "fast", "broken: tell"},
		"which has a check that needs a step":   {"a", "package", "broken: tell"},
		"uses \"installs\", which needs a step": {"a", "installs", "broken: tell"},
		"can't need other steps":                {"a", "fast", "broken: wrap"},
		"has to be a program that you install":  {"a", "fast", "risk: tell"},
	} {
		if _, err := with(try[0], try[1], try[2]); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", why, err)
		}
	}
	if _, err := Parse([]byte("checks: {a: {run: b, needs: [c]}}\nstages: [{name: fast, checks: [a]}]")); err == nil || !strings.Contains(err.Error(), "isn't a step") {
		t.Error(err)
	}
}

func TestAnAutomaticStageHasToDeploy(t *testing.T) {
	stage := "checks: {a: run}\nstages:\n  - {name: fast, checks: [a]}\n  - {name: qa, environment: 'https://qa.example/version', checks: [a], automatic: true"
	if c, err := Parse([]byte(stage + ", deploy: railway}\n")); err != nil || !c.Stages[1].Automatic {
		t.Errorf("%+v, %v", c, err)
	}
	if _, err := Parse([]byte(stage + "}\n")); err == nil {
		t.Error("nothing says how commits get there")
	}
}

func TestWhatAStageAsksForNeedsAStepThatHearsIt(t *testing.T) {
	for stage, want := range map[string]string{
		"deploy: tag, asks: [version]":                  "",
		"deploy: railway, asks: [version]":              "",
		"deploy: tag, asks: [version, version]":         "each once",
		"deploy: tag, asks: [a b]":                      "can't ask for",
		"deploy: tag, asks: [version], automatic: true": "nobody is there",
		"deploy: [package, use], asks: [version]":       "",
		"deploy: package, asks: [version]":              "nothing hears",
	} {
		_, err := Parse([]byte("checks: {a: run}\nsteps: {tag: run, package: run, use: {run: it, needs: [package]}}\nstages:\n  - {name: fast, checks: [a]}\n" +
			"  - {name: published, environment: 'https://qa.example/version', checks: [a], " + stage + "}\n"))
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", stage, err)
		}
	}
}

func TestRunsOnForSteps(t *testing.T) {
	for _, s := range []string{"run: ship, runs_on: ../x", "run: ship, runs_on: box, gives: [url]", "use: deploy, runs_on: box", "run: ship, runs_on: box, on: worker"} {
		if _, err := Parse(withSteps("publish", "  publish: {"+s+"}\n")); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
	for _, worker := range []string{"box", "default"} {
		c, err := Parse(withSteps("publish", "  publish: {run: ship, runs_on: "+worker+", secrets: [KEY]}\n"))
		if err != nil || (c.Steps["publish"].RunsOn == "") != (worker == "default") {
			t.Fatal(worker, err)
		}
	}
}
