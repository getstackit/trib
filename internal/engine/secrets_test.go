package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSecretsAreResolvedOncePerAttempt(t *testing.T) {
	t.Setenv("TRIB_SECRET_ROTATING", "a=b")
	t.Setenv("TRIB_SECRET_EMPTY", "")
	if names := secretNames(); !slices.Contains(names, "ROTATING") || slices.Contains(names, "EMPTY") {
		t.Fatal("offered the wrong keys")
	}
	job := StepJob{Secrets: []string{"ROTATING"}, Gives: []string{"id"}}
	values, err := secretEnv(job)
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
		if _, err := p.resolve(project, job); err == nil {
			t.Fatalf("allowed another project %q", project)
		}
	}
	t.Setenv(SecretProjectVariable, "one")
	if _, err := secretEnv(job); err != nil {
		t.Fatal(err)
	}
	job.Check = "other"
	if _, err := secretEnv(job); err == nil {
		t.Fatal("allowed another step")
	}
}

func TestSecretPolicyNeverFallsBack(t *testing.T) {
	t.Setenv("TRIB_SECRET_TOKEN", "fallback")
	job := StepJob{Check: "publish", Secrets: []string{"TOKEN"}}
	const rule = "- {name: TOKEN, env: TOKEN, steps: [publish]}\n"
	for _, body := range []string{"[]", "invalid private", "- {name: TOKEN, env: TOKEN}", rule + rule, rule + "---\n[]", rule + "- {private: bad}"} {
		useSecretFile(t, body)
		if _, err := secretEnv(job); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("accepted or printed an invalid rule")
		}
	}
	for _, path := range []string{"", "relative", filepath.Join(t.TempDir(), "missing")} {
		t.Setenv(secretFile, path)
		if _, err := secretEnv(job); err == nil {
			t.Fatal("bypassed missing rules")
		}
	}
}
