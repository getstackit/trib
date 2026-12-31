package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

func TestWorkers(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "--quiet", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Chdir(dir)
	t.Setenv(commandVariable, "sleep 60")
	ctx := context.Background()
	file := func(n string) string { return filepath.Join(dir, ".git", "trib-workers", n+".pid") }
	ask := func(want int) {
		t.Helper()
		if a, err := workers(ctx, adapter.WorkersRequest{Want: want}); err != nil || a.Have != want {
			t.Fatalf("%+v, %v", a, err)
		}
	}
	t.Cleanup(func() { ask(0) })
	gone := func(pid int) bool {
		// They are this process's children here, so somebody has to notice that they ended.
		syscall.Wait4(pid, nil, syscall.WNOHANG, nil)
		when, err := started(ctx, pid)
		if err != nil {
			t.Fatal(err)
		}
		return when == ""
	}

	worker := func(n string) int {
		t.Helper()
		pid, err := running(ctx, file(n))
		if err != nil {
			t.Fatal(err)
		}
		return pid
	}
	ask(2)
	first, second := worker("0"), worker("1")
	if first == 0 || second == 0 {
		t.Fatal("they don't run")
	}
	ask(2)
	if worker("0") != first || worker("1") != second {
		t.Error("it started others for the same number")
	}

	t.Run("unavailable process information", func(t *testing.T) {
		bin := t.TempDir()
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		for _, script := range []string{"exit 1", "exit 0"} {
			if err := os.WriteFile(filepath.Join(bin, "ps"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, want := range []int{2, 0} {
				if _, err := workers(ctx, adapter.WorkersRequest{Want: want}); err == nil {
					t.Fatalf("accepted unavailable process information for %d workers", want)
				}
			}
		}
	})
	if worker("0") != first || worker("1") != second {
		t.Fatal("lost a worker while ps was unavailable")
	}

	syscall.Kill(first, syscall.SIGKILL)
	for start := time.Now(); !gone(first) && time.Since(start) < 10*time.Second; time.Sleep(10 * time.Millisecond) {
	}
	ask(2)
	if now := worker("0"); now == 0 || now == first {
		t.Error("it didn't replace the one that ended")
	}

	ask(1)
	for start := time.Now(); !gone(second); time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatal("the second one goes on")
		}
	}
	if worker("0") == 0 {
		t.Error("it stopped the wrong one")
	}
	if _, err := os.Stat(file("1")); err == nil {
		t.Error("it still thinks that there are two")
	}
}

func TestNoUntrackedWorker(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(commandVariable, "sleep 60")
	t.Run("missing ps", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, err := workers(t.Context(), adapter.WorkersRequest{Want: 1}); !errors.Is(err, exec.ErrNotFound) || !strings.Contains(err.Error(), "ps") {
			t.Fatalf("got %v", err)
		}
	})
	// A ps stub records the child's PID before the PID file write fails.
	bin := t.TempDir()
	record := filepath.Join(bin, "child")
	t.Setenv("RECORD", record)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(bin, "ps"), []byte("#!/bin/sh\necho \"$4\" > \"$RECORD\"\necho 'S start'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := start(t.Context(), filepath.Join(dir, "worker"), dir, "sleep 60"); err == nil {
		t.Fatal("saved a PID in a directory")
	}
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		t.Fatalf("child PID %q", data)
	}
	if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		t.Fatal("untracked worker remains")
	}
}
