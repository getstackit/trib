package engine

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/config"
	"go.yaml.in/yaml/v3"
)

func TestSecretsAreResolvedOncePerAttempt(t *testing.T) {
	t.Setenv("TRIB_SECRET_ROTATING", "a=b")
	t.Setenv("TRIB_SECRET_EMPTY", "")
	if names := secretNames(); !slices.Contains(names, "ROTATING") || slices.Contains(names, "EMPTY") {
		t.Fatal("offered the wrong keys")
	}
	job := StepJob{Secrets: []string{"ROTATING"}, Gives: []string{"id"}}
	values, err := secretEnv(t.Context(), job.scheduled())
	if err != nil || !slices.Equal([]string{"ROTATING=a=b"}, values) {
		t.Fatal("wrong environment")
	}
	t.Setenv("TRIB_SECRET_ROTATING", "next")
	var out bytes.Buffer
	hide := values.mask(&out)
	hide.Write([]byte("key=a=b"))
	hide.flush()
	if out.String() != "key=***" {
		t.Fatal("used the wrong value for redaction")
	}
	file := filepath.Join(t.TempDir(), "gives")
	if err := os.WriteFile(file, []byte("id=a=b"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := hide.readGiven(file, job); err == nil {
		t.Fatal("gave an unmasked secret")
	}
}

func useSecretFile(t *testing.T, body string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "policy.yaml")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(secretFile, path)
}

func TestSecretPolicy(t *testing.T) {
	t.Setenv("TRIB_SECRET_TOKEN", "unlisted")
	t.Setenv("TRIB_SECRET_PROD", "private")
	useSecretFile(t, `
- {project: one, name: TOKEN, env: PROD, steps: [publish]}
- {project: two, name: OTHER, env: PROD, steps: [deploy]}
`)
	p, err := loadSecretPolicy()
	if err != nil || !slices.Equal(p.names("one"), []string{"TOKEN"}) ||
		!slices.Equal(p.names("two"), []string{"OTHER"}) || len(p.names("")) != 0 {
		t.Fatal("wrong worker offer", err)
	}
	job := StepJob{Check: "publish", Secrets: []string{"TOKEN"}, Command: `test "$TOKEN" = private && test -z "$TRIB_SECRETS_FILE$TRIB_SECRET_PROD" && echo "$TOKEN"`}
	l := &Local{project: "one", policy: p}
	var out bytes.Buffer
	var res Result
	if err := l.check(t.Context(), job.scheduled(), t.TempDir(), t.TempDir(), &out, &res); err != nil || !res.Passed() || out.String() != "***\n" {
		t.Fatal("failed to supply and redact the requested value", err)
	}
	for _, project := range []string{"", "two", "unknown"} {
		if _, err := p.resolve(t.Context(), project, job.scheduled()); err == nil {
			t.Fatalf("allowed another project %q", project)
		}
	}
	t.Setenv(SecretProjectVariable, "one")
	if _, err := secretEnv(t.Context(), job.scheduled()); err != nil {
		t.Fatal(err)
	}
	job.Check = "other"
	if _, err := secretEnv(t.Context(), job.scheduled()); err == nil {
		t.Fatal("allowed another step")
	}
}

func TestSecretPolicyNeverFallsBack(t *testing.T) {
	t.Setenv("TRIB_SECRET_TOKEN", "fallback")
	job := StepJob{Check: "publish", Secrets: []string{"TOKEN"}}
	const rule = "- {name: TOKEN, env: TOKEN, steps: [publish]}\n"
	for _, body := range []string{"[]", "invalid private", "- {name: TOKEN, env: TOKEN}", rule + rule, rule + "---\n[]", rule + "- {private: bad}"} {
		useSecretFile(t, body)
		if _, err := secretEnv(t.Context(), job.scheduled()); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("accepted or printed an invalid rule")
		}
	}
	for _, path := range []string{"", "relative", filepath.Join(t.TempDir(), "missing")} {
		t.Setenv(secretFile, path)
		if _, err := secretEnv(t.Context(), job.scheduled()); err == nil {
			t.Fatal("bypassed missing rules")
		}
	}
}

func fakeProvider(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "trib-secrets-store"), []byte("#!/bin/sh\nset -eu\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestSecretProvider(t *testing.T) {
	useSecretFile(t, "- {name: TOKEN, provider: store, ref: private/path, steps: [publish]}")
	file := filepath.Join(t.TempDir(), "called")
	t.Setenv("TRIB_PROVIDER_STORE_LOG", file)
	t.Setenv("TRIB_PROVIDER_OTHER_KEY", "private")
	t.Setenv("TRIB_SECRET_TOKEN", "private")
	t.Setenv("TRIB_ADAPTER_LOGIN_KEY", "private")
	fakeProvider(t, `
test "$PWD" = /
test -z "${TRIB_PROVIDER_OTHER_KEY-}${TRIB_SECRET_TOKEN-}${TRIB_ADAPTER_LOGIN_KEY-}${TRIB_SECRETS_FILE-}"
test "$(cat)" = '{"version":1,"ask":"secret","ref":"private/path"}'
echo x >> "$TRIB_PROVIDER_STORE_LOG"
printf '{"value":"issued-%s"}' "$(wc -l < "$TRIB_PROVIDER_STORE_LOG" | tr -d ' ')"
`)
	p, err := loadSecretPolicy()
	if err != nil || !slices.Equal(p.names(""), []string{"TOKEN"}) {
		t.Fatal("missing provider offer", err)
	}
	job := StepJob{Check: "publish", Secrets: []string{"TOKEN", "DENIED"}}
	if _, err := p.resolve(t.Context(), "", job.scheduled()); err == nil {
		t.Fatal("allowed unknown key")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("provider ran before authorization")
	}
	job.Secrets = []string{"TOKEN"}
	for _, expected := range []string{"issued-1", "issued-2"} {
		job.Command = `test -z "$TRIB_PROVIDER_STORE_LOG$TRIB_PROVIDER_OTHER_KEY$TRIB_SECRET_TOKEN" && test "$TOKEN" = ` + expected + ` && echo "$TOKEN"`
		var out bytes.Buffer
		var res Result
		if err := (&Local{policy: p}).check(t.Context(), job.scheduled(), t.TempDir(), t.TempDir(), &out, &res); err != nil || !res.Passed() || out.String() != "***\n" {
			t.Fatal("failed to fetch or mask a fresh credential", err)
		}
	}
}

func TestSecretProviderFailureIsPrivate(t *testing.T) {
	useSecretFile(t, "- {name: TOKEN, provider: store, ref: private, steps: [publish]}")
	t.Setenv("TRIB_SECRET_TOKEN", "fallback")
	job := StepJob{Check: "publish", Secrets: []string{"TOKEN"}}
	for _, script := range []string{
		"echo private >&2; echo private; exit 1",
		"echo private",
		`echo '{"value":""}'`,
		`echo '{"value":"private\u0000"}'`,
		`printf '{"value":"%070000d"}' 0`,
	} {
		fakeProvider(t, script)
		if env, err := secretEnv(t.Context(), job.scheduled()); err == nil || env != nil || strings.Contains(err.Error(), "private") {
			t.Fatal("returned a private failure or used a fallback")
		}
	}
}

func TestSecretSourceIsUnambiguous(t *testing.T) {
	for _, source := range []string{"provider: ../tool, ref: private", "provider: store", "env: KEY, ref: private", "env: KEY, provider: store, ref: private"} {
		useSecretFile(t, "- {name: TOKEN, steps: [publish], "+source+"}")
		if _, err := loadSecretPolicy(); err == nil {
			t.Fatalf("accepted %s", source)
		}
	}
}

func TestSecretStageComesFromWatcher(t *testing.T) {
	useSecretFile(t, "- {name: TOKEN, env: PROD, steps: [publish], stage: production}")
	t.Setenv("TRIB_SECRET_PROD", "private")
	t.Setenv("TRIB_STAGE", "production")
	for _, stage := range []string{"", "staging", "production"} {
		j := StepJob{Check: "publish", Stage: stage, Command: "export TRIB_STAGE=production", Secrets: []string{"TOKEN"}}
		step, ok := (SentJob{Job: j.scheduled().wire()}).execution().step()
		if !ok {
			t.Fatal("missing step")
		}
		_, err := secretEnv(t.Context(), step.scheduled())
		if (err == nil) != (stage == "production") {
			t.Errorf("unexpected decision for %q: %v", stage, err)
		}
	}
}

func TestWorkerReceivesSecretStage(t *testing.T) {
	useSecretFile(t, "- {name: TOKEN, env: PROD, steps: [publish], stage: production}")
	t.Setenv("TRIB_SECRET_PROD", "private")
	a, b := shareFixture(t, newSerialFixture(t))
	_, addr := pooled(t, b)
	worker(t, a, addr, "other=1", 1)
	var step config.Step
	if err := yaml.Unmarshal([]byte(`{run: 'test "$TOKEN" = private && echo "$TOKEN"', secrets: [TOKEN]}`), &step); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	_, out, err := b.tryStep(ctx, "publish", step, a.git("rev-parse", "HEAD"), []string{"TRIB_STAGE=production"}, nil, false, func(string) {})
	if err != nil || out.all.String() != "***\n" {
		t.Fatal("worker did not run the authorized step", err)
	}
}

func TestCheckSecretsRequireAnExplicitGrant(t *testing.T) {
	t.Setenv("TRIB_SECRET_TOKEN", "private")
	job := CheckJob{Check: "fetch", Kind: "fast", Secrets: []string{"TOKEN"}}.scheduled()
	for _, rules := range []secretPolicy{
		nil,
		{"": {"TOKEN": {Env: "TOKEN", Steps: []string{"fetch"}}}},
		{"": {"TOKEN": {Env: "TOKEN", Checks: []string{"other"}}}},
		{"": {"TOKEN": {Env: "TOKEN", Checks: []string{"fetch"}, Stage: "soak"}}},
	} {
		if _, err := rules.resolve(t.Context(), "", job); err == nil {
			t.Error("a check got a credential without a grant")
		}
	}
	legacy := Offer{Steps: true, Secrets: []string{"TOKEN"}}
	if legacy.trusted(job) {
		t.Error("sent a secret check to a legacy worker")
	}
	checks := Offer{Steps: true, CheckSecrets: []string{"TOKEN"}}
	if !checks.trusted(job) || checks.trusted(StepJob{Check: "fetch", Secrets: []string{"TOKEN"}}.scheduled()) {
		t.Error("worker confused step and check credentials")
	}
}

func TestCheckSecretsOnWorker(t *testing.T) {
	useSecretFile(t, "- {name: TOKEN, env: READ, checks: [fetch], stage: fast}")
	t.Setenv("TRIB_SECRET_READ", "read-only")
	a, b := shareFixture(t, newSerialFixture(t))
	pool, addr := pooled(t, b)
	worker(t, a, addr, "fast=1", 1)
	c, err := config.Parse([]byte(`
checks:
  fetch:
    env: []
    secrets: [TOKEN]
    run: test "$TOKEN" = read-only && test -z "$TRIB_SECRET_READ$TRIB_GIVES" && test ! -f left && touch left && echo "$TOKEN"
stages: [{name: fast, checks: [fetch]}]
`))
	if err != nil {
		t.Fatal(err)
	}
	plan := plannedCheck{name: "fetch", kind: "fast", Check: c.Checks["fetch"]}
	j := plan.jobFor(a.git("rev-parse", "HEAD"))
	j.Keep = true
	plain := j
	plain.Secrets = nil
	if executionOf(j) == executionOf(plain) {
		t.Error("coalesced checks with different secret requests")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for range 2 {
		var out bytes.Buffer
		res, err := pool.Run(ctx, j.scheduled(), &out)
		if err != nil || !res.Passed() || out.String() != "***\n" {
			t.Fatal("expected a clean checkout and a masked value", err)
		}
	}
}
