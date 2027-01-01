package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTLXDoesNotRequireTLC(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	// A broken reference installation must only fail the reference check.
	cache := filepath.Join(dir, "trib", "formal")
	if err := os.MkdirAll(cache, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, digest+".jar"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := tools("tlc"); !errors.Is(err, errWrongChecksum) {
		t.Fatalf("expected TLC checksum failure, got %v", err)
	}

	script := `#!/bin/sh
[ "$1" = where ] && [ "$2" = "` + tlx + `" ] || exit 1
echo "$PATH"
`
	if err := os.WriteFile(filepath.Join(dir, "mise"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := tools("tlx")
	if err != nil {
		t.Fatal(err)
	}
	if r.jar != "" || r.bin != filepath.Join(dir, "tlx") {
		t.Fatalf("unexpected TLX installation: %+v", r)
	}
}
