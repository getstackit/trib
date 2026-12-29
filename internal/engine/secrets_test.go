package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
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
