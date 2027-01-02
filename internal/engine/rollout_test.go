package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

// testSecrets are what every machine in the tests has for steps.
var testSecrets = map[string]string{"KEY": "key-of-the-deployment", "CDN": "key-of-the-cdn",
	"LINES": "first line\nsecond line\n", "LONGER": "a second line too"}

// rolling is withDeploys, where production takes the given parts, and LOG in the steps stands
// for the fixture's log. It returns the commit that has them, which runs everywhere.
func rolling(t *testing.T, deploy, steps string) (a, b *fixture, production *host, first string) {
	a, b, staging, production, _ := withDeploys(t)
	file := strings.Replace(a.git("show", "HEAD:trib.yaml"), "deploy: test", "deploy: "+deploy, 1)
	a.write("trib.yaml", strings.TrimSpace(file)+"\nsteps:\n"+strings.ReplaceAll(steps, "LOG", a.log+".steps"))
	a.write("src/file", "")
	a.commit("deploy with steps")
	a.git("push", "-q", "origin", "main")
	first = a.git("rev-parse", "main")
	staging.running.Store(first)
	production.running.Store(first)
	return a, b, production, first
}

func (f *fixture) stepped() string {
	data, _ := os.ReadFile(f.log + ".steps")
	return string(data)
}

func (f *fixture) asks(from, commit string) {
	f.t.Helper()
	if _, err := f.ask(f.t.Context(), "production", Ask{Commit: commit, From: from, Time: time.Now()}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) passed(commit string) {
	f.t.Helper()
	eventually(f.t, "production passes", func() bool { return f.shared("confidence/production") == commit })
}

func TestStepsDeployInOrder(t *testing.T) {
	key, cdn := testSecrets["KEY"], testSecrets["CDN"]
	a, b, production, first := rolling(t, "[migrate, test, purge]", `
  migrate:
    run: test -f trib.yaml && echo "migrate $TRIB_COMMIT $TRIB_FROM $TRIB_STAGE $KEY $CDN$TRIB_SECRET_CDN" >>LOG; echo "it says $KEY"; test ! -e bad
    secrets: [KEY]
  purge: {use: test, with: {zone: eu, log: LOG}, secrets: [CDN]}
`)
	_, address := pooled(t, b)
	worker(t, a, address, "other=2", 2)
	b.answers("purge", "1")
	b.watch()
	a.passed(first)
	b.deploying("deploying")
	a.asks(first, first)
	eventually(t, "the adapter has its turn", func() bool { return a.promoted().Why == "test is deploying" })
	if p := a.promoted(); p.Rollout == nil || p.Rollout.Done != 1 || p.URL != "https://host.example" {
		t.Errorf("%+v", p)
	}
	migrated := "migrate " + first + " " + first + " production " + key + " \n"
	if got := a.stepped(); got != migrated {
		t.Fatalf("the steps did:\n%s", got)
	}
	b.deploying("deployed")
	eventually(t, "it failed", func() bool { return a.promoted().Ended != nil })
	if p := a.promoted(); p.State != PromotionStateFailed || p.Why != "purge: it failed: with ***" {
		t.Errorf("%+v", p)
	}
	if got := a.stepped(); got != migrated+"purge production eu "+cdn+" \n" {
		t.Errorf("the steps did:\n%s", got)
	}

	// Once the last part is done, the environment has the last word.
	b.answers("purge", "0")
	production.running.Store("")
	a.asks(first, first)
	eventually(t, "everything ran", func() bool { p := a.promoted(); return p.Rollout != nil && p.Rollout.Done == 3 })
	if p := a.promoted(); p.Ended != nil {
		t.Errorf("done before it runs there: %+v", p)
	}
	production.running.Store(first)
	eventually(t, "it is done", func() bool { return a.promoted().State == PromotionStateDone })

	reports := a.git("--git-dir="+a.git("remote", "get-url", "origin"), "show", protocol.Done+"production:")
	if said := b.said() + reports; strings.Contains(said, key) || strings.Contains(said, cdn) || !strings.Contains(said, "***") {
		t.Errorf("secrets show:\n%s", said)
	}
}

// A check that fails with files kept from before runs again without them. A step must not.
func TestAFailedStepRunsOnce(t *testing.T) {
	a, b, _, first := rolling(t, "release", `
  release: echo ran >>LOG; echo no room; exit 1
`)
	_, address := pooled(t, b)
	worker(t, a, address, "other=2", 2)
	b.watch()
	a.passed(first)
	for tries := range 2 {
		if err := a.promote(first, first); !errors.Is(err, ErrRefused) || !strings.Contains(a.out.String(), "release: it failed: no room") {
			t.Fatalf("%v\n%s", err, a.out)
		}
		if got := strings.Count(a.stepped(), "ran"); got != tries+1 {
			t.Errorf("ran %d times for %d promotions", got, tries+1)
		}
	}
}

func TestAStepThatIsNotDoneYet(t *testing.T) {
	a, b, _, first := rolling(t, "[review, after]", `
  review: echo asked >>LOG; test -e LOG.ok || { echo in review; exit 75; }
  after: echo after >>LOG
`)
	b.watch()
	a.passed(first)
	a.asks(first, first)
	eventually(t, "it is asked again", func() bool {
		p := a.promoted()
		return p.Why == "review isn't done yet: in review" && p.Rollout.Tries > 1
	})
	if err := os.WriteFile(a.log+".steps.ok", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	eventually(t, "it is done", func() bool { return a.promoted().State == PromotionStateDone })
	if got := a.stepped(); !strings.HasSuffix(got, "asked\nafter\n") {
		t.Errorf("the steps did:\n%s", got)
	}
}

// Between two parts, and two tries of one, nothing is under way, so the next trib watch goes on.
func TestTheNextWatchGoesOnWithARollout(t *testing.T) {
	a, b, _, first := rolling(t, "[one, two, three]", `
  one: echo one >>LOG
  two: echo two >>LOG
  three: echo three >>LOG
`)
	asked := Ask{Commit: first, From: first, Time: time.Now()}
	id, err := a.ask(t.Context(), "production", asked)
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	data, err := json.Marshal(PromotionReport{Past: []Promotion{{Ask: asked, ID: id, State: PromotionStateDeploying,
		Rollout: &Rollout{Parts: []string{"one", "two", "three"}, Done: 1, Tries: 3, Began: &began}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.repo.publish(t.Context(), protocol.Done+"production", string(data), true); err != nil {
		t.Fatal(err)
	}
	b.watch()
	eventually(t, "it is done", func() bool { return a.promoted().State == PromotionStateDone })
	if got := a.stepped(); got != "two\nthree\n" {
		t.Errorf("the steps did:\n%s", got)
	}
}

func TestAStepThatTakesTooLong(t *testing.T) {
	a, b, _, first := rolling(t, "[slow, after]", `
  slow: {run: "echo slow >>LOG; sleep 600", limit: 1s}
  after: echo after >>LOG
`)
	b.watch()
	a.passed(first)
	if err := a.promote(first, first); !errors.Is(err, ErrRefused) || !strings.Contains(a.out.String(), "slow: it took more than 1s, so trib stopped it") {
		t.Errorf("%v\n%s", err, a.out)
	}
	if got := a.stepped(); got != "slow\n" {
		t.Errorf("the steps did:\n%s", got)
	}
}

func TestAStepThatWasCutOff(t *testing.T) {
	const steps = `
  release: echo release >>LOG; test -e LOG.ok || sleep 600
`
	t.Run("with trib watch", func(t *testing.T) {
		a, b, _, first := rolling(t, "release", steps)
		stop := b.watch()
		a.passed(first)
		a.asks(first, first)
		eventually(t, "it runs", func() bool { return a.stepped() != "" })
		stop()
		c := &fixture{newTrib(b.repo, b.backend, b.Trib.out), t, b.out, b.log}
		c.watch()
		cutOff(t, a, "trib watch was replaced while release ran")
	})
	t.Run("with its worker", func(t *testing.T) {
		a, b, _, first := rolling(t, "release", steps)
		_, address := pooled(t, b)
		stop := worker(t, a, address, "other=2", 2)
		b.watch()
		a.passed(first)
		a.asks(first, first)
		eventually(t, "it runs", func() bool { return a.stepped() != "" })
		worker(t, a, address, "other=2", 2)
		stop()
		cutOff(t, a, "nobody can tell how it ended")
	})
}

func cutOff(t *testing.T, a *fixture, why string) {
	t.Helper()
	eventually(t, "it is over", func() bool { return a.promoted().Ended != nil })
	if p := a.promoted(); p.State != PromotionStateFailed || !p.Uncertain || !strings.Contains(p.Why, why) {
		t.Errorf("%+v", p)
	}
	time.Sleep(200 * time.Millisecond)
	if got := a.stepped(); got != "release\n" {
		t.Errorf("the steps did:\n%s", got)
	}
}

func TestAStepGoesWhereItsSecretsAre(t *testing.T) {
	a, b, _, first := rolling(t, "release", `
  release: {run: "echo ran >>LOG", secrets: [KEY, ELSEWHERE]}
`)
	p, address := pooled(t, b)
	p.quiet = 5 * time.Second // trigger the missing-worker notice within eventually's wait
	worker(t, a, address, "other=2", 2)
	b.watch()
	a.passed(first)
	a.asks(first, first)
	eventually(t, "it says what is missing", func() bool {
		return a.promoted().Why == "release waits, because no worker takes release and has KEY, ELSEWHERE"
	})
	job := StepJob{Secrets: []string{"KEY", "ELSEWHERE"}}.scheduled()
	for i, tt := range []struct {
		offer Offer
		job   Job
		want  bool
	}{
		{Offer{Steps: true, Secrets: []string{"ELSEWHERE", "KEY"}}, job, true},
		{Offer{Steps: true, Secrets: []string{"KEY"}}, job, false},
		{Offer{Steps: true}, StepJob{}.scheduled(), true},
		{Offer{}, StepJob{}.scheduled(), false}, // an older one, which would run it twice
		{Offer{}, Job{}, true},
	} {
		if tt.offer.trusted(tt.job) != tt.want {
			t.Errorf("%d: %+v gets %+v: %v", i, tt.offer, tt.job, !tt.want)
		}
	}
}

// Two releases at once could undo each other's work.
func TestAPromotionWaitsForTheStepBeforeIt(t *testing.T) {
	a, b, _, first := rolling(t, "[one, two]", `
  one: echo "one $TRIB_PROMOTION" >>LOG; while test ! -e LOG.ok; do sleep 0.05; done
  two: echo "two $TRIB_PROMOTION" >>LOG
`)
	b.watch()
	a.passed(first)
	a.asks(first, first)
	eventually(t, "it runs", func() bool { return a.stepped() != "" })
	before := a.promoted()
	a.asks(first, first)
	eventually(t, "the next one waits", func() bool {
		p := a.promoted()
		return p.ID != before.ID && strings.HasPrefix(p.Why, "waits until one has ended")
	})
	if err := os.WriteFile(a.log+".steps.ok", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the next one is done", func() bool { return a.promoted().State == PromotionStateDone })
	next := a.promoted().ID
	if got := a.stepped(); got != "one "+before.ID+"\none "+next+"\ntwo "+next+"\n" {
		t.Errorf("the steps did:\n%s", got)
	}
}

func TestSecretsAreHidden(t *testing.T) {
	job := StepJob{Secrets: []string{"LINES", "LONGER"}}
	for _, chunk := range []int{1, 3, 7, 1000, 1 << 20} {
		var out bytes.Buffer
		values, err := secretEnv(t.Context(), job.scheduled())
		if err != nil {
			t.Fatal(err)
		}
		m := values.mask(&out)
		text := "a first line, a second line too\nfirst line" + strings.Repeat("x", 100<<10) + "second line"
		for rest := text; rest != ""; {
			n := min(chunk, len(rest))
			m.Write([]byte(rest[:n]))
			rest = rest[n:]
		}
		m.flush()
		if want := "a ***, ***\n***" + strings.Repeat("x", 100<<10) + "***"; out.String() != want {
			t.Errorf("in pieces of %d: %d bytes, not %d: %.60q", chunk, out.Len(), len(want), out.String())
		}
	}
	for _, kv := range cleanEnv() {
		if strings.HasPrefix(kv, secretPrefix) {
			t.Errorf("a check gets %s", kv)
		}
	}
}

func TestStepsHearWhatWasAsked(t *testing.T) {
	a, b, _, first := rolling(t, "tag\n    asks: [version, train]", `
  tag: {run: 'echo "$TRIB_ASKED_version: $TRIB_ASKED_train" >>LOG'}
`)
	b.watch()
	a.passed(first)
	a.asks(first, first)
	eventually(t, "it is refused", func() bool { return a.promoted().Ended != nil })
	if p := a.promoted(); p.State != PromotionStateRefused || !strings.Contains(p.Why, "asks for version and train") {
		t.Fatalf("%+v", p)
	}
	opts := PromoteOptions{Branch: "main", Stage: "production", Commit: first, From: first, With: map[string]string{"version": "v1.2.0"}, Wait: WaitOptions{NoWait: true}}
	if err := a.Promote(t.Context(), opts); err == nil || !strings.Contains(err.Error(), "-with train=") {
		t.Fatalf("without the train: %v", err)
	}
	for _, long := range []string{"two\nlines", strings.Repeat("long", 100)} {
		opts.With["train"] = long
		if err := a.Promote(t.Context(), opts); err == nil || !strings.Contains(err.Error(), "train has to be one line") {
			t.Fatalf("with a long text: %v", err)
		}
	}
	opts.With["train"] = "winter"
	if err := a.Promote(t.Context(), opts); err != nil {
		t.Fatal(err)
	}
	eventually(t, "it is done", func() bool { return a.promoted().State == PromotionStateDone })
	if got := a.stepped(); got != "v1.2.0: winter\n" {
		t.Errorf("the step heard:\n%s", got)
	}
	if said := strings.Join(a.promoted().Said(), ", "); said != "train winter, version v1.2.0" {
		t.Errorf("kept %q", said)
	}
}

func TestAnAdapterSaysWhatTheEnvironmentRuns(t *testing.T) {
	a, b, staging, _, _ := withDeploys(t)
	file := a.git("show", "HEAD:trib.yaml")
	i := strings.LastIndex(file, "environment: ")
	file = file[:i] + "environment: test\n    asks: [version]" + file[i+strings.Index(file[i:], "\n"):]
	a.write("trib.yaml", file)
	a.commit("let the adapter say it")
	a.git("push", "-q", "origin", "main")
	first := a.git("rev-parse", "main")
	staging.running.Store(first)
	b.answers("deploy", `{"state": "deployed", "services": [{"name": "one", "commit": "`+first+`"}]}`)
	b.watch()
	eventually(t, "it is known", func() bool { return a.shared("env/production") == first })
	b.answers("deploy", `{"state": "deployed", "services": [{"name": "one", "commit": "`+first+`"}, {"name": "two", "commit": "`+a.git("rev-parse", "main~1")+`"}]}`)
	config, err := b.repo.config("origin/main")
	if err != nil {
		t.Fatal(err)
	}
	stage, err := config.Stage("production")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.runningByAdapter(t.Context(), stage); err == nil || !strings.Contains(err.Error(), "and two runs") {
		t.Errorf("with two versions there: %v", err)
	}
	b.answers("deploy", `{"state": "deployed", "services": [{"name": "one", "commit": "`+first+`"}]}`)
	a.passed(first)
	a.asks(first, first)
	eventually(t, "it is refused without a version", func() bool {
		return a.promoted().State == PromotionStateRefused && strings.Contains(a.promoted().Why, "asks for version")
	})
	if _, err := a.ask(t.Context(), "production", Ask{Commit: first, From: first, Time: time.Now(), With: map[string]string{"version": "v2.0.0"}}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "it is done", func() bool { return a.promoted().State == PromotionStateDone })
	heard, err := os.ReadFile(filepath.Join(b.repo.Dir, ".git", "heard-deploy"))
	if err != nil || !strings.Contains(string(heard), `"with":{"version":"v2.0.0"}`) {
		t.Errorf("the adapter didn't hear the version, %v", err)
	}
}

// Both watchers have seen the same acceptance. Whichever one records the start first
// gets to run the step, even when its replacement is the one with stale information.
func TestOnlyOneWatcherStartsAStep(t *testing.T) {
	t.Run("local", func(t *testing.T) { testOneWatcher(t, false) })
	t.Run("git", func(t *testing.T) { testOneWatcher(t, true) })
}

func testOneWatcher(t *testing.T, gitTransport bool) {
	for _, winner := range []string{"older", "newer"} {
		t.Run(winner, func(t *testing.T) {
			a, b, _, first := rolling(t, "release", "  release: echo release >>LOG\n")
			if gitTransport {
				// The second watcher inherits this remote when it copies the first.
				a.useGitTransport()
				b.useGitTransport()
			}
			ctx := t.Context()
			a.asks(first, first)
			if err := b.repo.fetch(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			config, err := b.repo.config(first)
			if err != nil {
				t.Fatal(err)
			}
			stage, err := config.Stage("production")
			if err != nil {
				t.Fatal(err)
			}
			b.events = asWatch(b, time.Hour)
			older := &promoter{Trib: b.Trib, branch: "main"}
			id, ask, err := older.asked(stage.Name)
			if err != nil || id == "" {
				t.Fatalf("request %q: %v", id, err)
			}
			now := Promotion{Ask: ask, ID: id, Plan: first, State: PromotionStateDeploying, Accepted: time.Now().UTC()}
			if err := older.report(ctx, stage, &PromotionReport{Past: []Promotion{now}}); err != nil {
				t.Fatal(err)
			}
			c := b.again()
			c.events = asWatch(c, 0)
			newer := &promoter{Trib: c.Trib, branch: "main"}
			one, two := older, newer
			if winner == "newer" {
				one, two = two, one
			}
			if err := one.advance(ctx, config, first, stage); err != nil {
				t.Fatal(err)
			}
			one.steps.wg.Wait()
			err = two.advance(ctx, config, first, stage)
			two.steps.wg.Wait()
			if got := a.stepped(); got != "release\n" {
				t.Fatalf("steps: %q, second watcher: %v", got, err)
			}
			if err == nil || two.steps.by[stage.Name] != nil {
				t.Error("second watcher claimed the step")
			}
			// The losing writer must not replace the claim seen on a fresh fetch.
			if err := a.repo.fetch(ctx, "main"); err != nil {
				t.Fatal(err)
			}
			rep, err := a.repo.promotions(stage.Name)
			if err != nil {
				t.Fatal(err)
			}
			got := rep.answer(id).Rollout
			started := one.steps.by[stage.Name]
			if got == nil || started == nil || got.Running != "release" || got.Attempt == "" || got.Attempt != started.attempt {
				t.Fatalf("published rollout %+v does not match the winning step", got)
			}
		})
	}
}

// Changing main from a rollout to one adapter must not skip the candidate's
// migration, even if another watcher has to finish the rollout.
func TestDeploymentUsesCandidateSteps(t *testing.T) {
	a, b, _, first := rolling(t, "[migrate, test]", "  migrate: echo migrate >>LOG\n")
	stop := b.watch()
	a.passed(first)
	stop()
	file := a.git("show", "HEAD:trib.yaml")
	a.write("trib.yaml", strings.Replace(file, "deploy: [migrate, test]", "deploy: test", 1)+"\n")
	a.recordStaged("simplify deployment")
	a.git("push", "-q", "origin", "main")
	b.deploying("deploying")
	stop = b.watch()
	a.asks(first, first)
	eventually(t, "the adapter starts", func() bool {
		_, err := os.Stat(filepath.Join(b.repo.Dir, ".git", "asked-deploy"))
		return err == nil
	})
	stop()
	if got := a.stepped(); got != "migrate\n" {
		t.Fatalf("before the adapter ran: %q", got)
	}
	b.deploying("deployed")
	b.watch()
	eventually(t, "the rollout finishes", func() bool { return a.promoted().State == PromotionStateDone })
	if got := a.stepped(); got != "migrate\n" {
		t.Errorf("after restart: %q", got)
	}
}

func TestDeploymentKeepsSingleAdapter(t *testing.T) {
	a, b, _, _, first := withDeploys(t)
	b.deploying("deploying")
	stop := b.watch()
	a.passed(first)
	a.asks(first, first)
	eventually(t, "the adapter starts", func() bool { return a.promoted().Started })
	stop()
	file := a.git("show", "HEAD:trib.yaml")
	a.write("trib.yaml", strings.Replace(file, "deploy: test", "deploy: release", 1)+"\nsteps:\n  release: echo unexpected >>"+a.log+".steps\n")
	a.recordStaged("replace the adapter")
	a.git("push", "-q", "origin", "main")
	b.deploying("deployed")
	b.watch()
	eventually(t, "the adapter finishes", func() bool { return a.promoted().Ended != nil })
	if got, p := a.stepped(), a.promoted(); got != "" || p.Rollout != nil || p.State != PromotionStateDone {
		t.Errorf("steps %q, promotion %+v", got, p)
	}
}

// A release that predates deployment settings borrows them from the branch
// only once. A restart after a later edit must still use that revision.
func TestDeploymentPinsFallback(t *testing.T) {
	a, _, _, _, first := withDeploys(t)
	candidate := a.git("rev-parse", first+"^")
	now := Promotion{Commit: candidate}
	p := promoter{Trib: a.Trib}
	check := func(head string) {
		t.Helper()
		config, err := a.repo.config(head)
		if err != nil {
			t.Fatal(err)
		}
		stage, err := config.Stage("production")
		if err != nil {
			t.Fatal(err)
		}
		_, deploy, err := p.deploymentPlan(config, head, stage, &now)
		if err != nil || now.Plan != first || len(deploy.Deploy) != 1 || deploy.Deploy[0] != "test" {
			t.Fatalf("plan %s deploy %v: %v", now.Plan, deploy.Deploy, err)
		}
	}
	check(first)
	a.write("trib.yaml", strings.Replace(a.git("show", "HEAD:trib.yaml"), "deploy: test", "deploy: another", 1)+"\n")
	a.recordStaged("change adapter")
	check(a.git("rev-parse", "HEAD"))
}

func TestDeploymentOfAnOlderStage(t *testing.T) {
	a, _, _, _, head := withDeploys(t)
	current, err := a.repo.config(head)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := current.Stage("production")
	if err != nil {
		t.Fatal(err)
	}
	file := a.git("show", "HEAD:trib.yaml")
	a.write("trib.yaml", strings.Replace(file, "deploy: test", "deploy: previous\n    lands: true", 1)+"\n")
	a.recordStaged("older deployment")
	now := Promotion{Commit: a.git("rev-parse", "HEAD")}
	if _, err := a.repo.config(now.Commit); err == nil {
		t.Fatal("accepted a retired stage requirement in the active policy")
	}
	p := promoter{Trib: a.Trib}
	_, deploy, err := p.deploymentPlan(current, head, stage, &now)
	if err != nil || len(deploy.Deploy) != 1 || deploy.Deploy[0] != "previous" {
		t.Fatalf("older deployment: %v, %v", deploy.Deploy, err)
	}
}
