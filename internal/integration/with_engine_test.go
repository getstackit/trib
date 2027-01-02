package integration

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEngineTiming(t *testing.T) {
	dir := t.TempDir()
	// Supply a clock and a no-op compiler so the test also runs without flock.
	for name, body := range map[string]string{
		"date": `read -r tick < "$TRIB_TIMINGS.clock" || exit 1
echo "$tick"
echo "$((tick+10))" > "$TRIB_TIMINGS.clock"`,
		"flock": "exit 0",
		"go":    `echo "$GOCACHE"`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	report := filepath.Join(dir, "timings")
	if err := os.WriteFile(report+".clock", []byte("1000\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("TRIB_TIMINGS", report)
	t.Setenv("GOCACHE", dir)
	cmd := exec.Command("../../script/with-engine", "time", "vet", "script/with-engine", "both", "sh", "-c", "exit 13")
	var exit *exec.ExitError
	if output, err := cmd.CombinedOutput(); !errors.As(err, &exit) || exit.ExitCode() != 13 {
		t.Fatalf("lost failure: %v %s", err, output)
	}
	if got, err := os.ReadFile(report); err != nil || string(got) != "vet_lock 10\nvet 30\n" {
		t.Fatalf("timings: %q %v", got, err)
	}
}
