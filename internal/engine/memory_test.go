package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"
)

const holdVariable = "TRIB_TEST_HOLDS_MEMORY"

// It is a program for the test below, and does nothing by itself.
func TestHoldMemory(t *testing.T) {
	if os.Getenv(holdVariable) == "" {
		t.Skip("only for TestMemoryOfACheck")
	}
	held := make([]byte, 80*megabyte)
	for i := range held {
		held[i] = 1
	}
	time.Sleep(2*nextLook + firstLook)
	runtime.KeepAlive(held)
}

func TestMemoryOfACheck(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("trib only knows this on Linux")
	}
	f := newFixture(t)
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The one that needs it is a child of a child, and the last run needs little.
	command := fmt.Sprintf("sh -c '%s=yes %s -test.run=^TestHoldMemory$; true'; true", holdVariable, program)
	res, err := newLocal(f.repo, 1).Run(context.Background(), Job{Check: "big", Commit: f.git("rev-parse", "HEAD"), Command: command}, discard{})
	if err != nil || !res.Passed() {
		t.Fatal(res, err)
	}
	if res.Memory < 80*megabyte || res.Memory > 400*megabyte {
		t.Errorf("it needed 80 MB and a little more, not %s", res.Memory)
	}
	res, err = newLocal(f.repo, 1).Run(context.Background(), Job{Check: "small", Commit: f.git("rev-parse", "HEAD"), Command: "true"}, discard{})
	if err != nil || res.Memory > 20*megabyte {
		t.Errorf("a check that does nothing needed %s, %v", res.Memory, err)
	}
}

func TestFamilyOfACommand(t *testing.T) {
	dir, page := t.TempDir(), Memory(os.Getpagesize())
	program := func(pid, parent, group int, state, began string, resident, shared int) {
		t.Helper()
		at := filepath.Join(dir, strconv.Itoa(pid))
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		stat := fmt.Sprintf("%d (a (b) c) %s %d %d 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 %s 0 0\n", pid, state, parent, group, began)
		for name, data := range map[string]string{"stat": stat, "statm": fmt.Sprintf("9999 %d %d 0 0 0 0\n", resident, shared)} {
			if err := os.WriteFile(filepath.Join(at, name), []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	f := family{root: 10, proc: dir}
	want := func(what string, pages int) {
		t.Helper()
		if got := f.look(0); got != Memory(pages)*page {
			t.Errorf("%s: %d pages, want %d", what, got/page, pages)
		}
	}
	program(1, 0, 1, "S", "1", 5000, 0)
	program(10, 1, 10, "S", "100", 12, 2)
	program(11, 10, 10, "S", "101", 103, 3)
	program(12, 11, 12, "S", "102", 1000, 0) // in a group of its own
	program(20, 1, 20, "S", "90", 7000, 0)   // somebody else's
	want("a command with a child and a grandchild", 10+100+1000)

	os.RemoveAll(filepath.Join(dir, "11"))
	program(12, 1, 12, "S", "102", 1000, 0)
	want("a grandchild whose parent ended", 10+1000)

	program(12, 1, 12, "S", "500", 3000, 0)
	want("a number that another program has now", 10)

	program(13, 1, 10, "S", "501", 40, 0)
	program(14, 10, 10, "Z", "502", 0, 0)
	want("one of its group that was never seen before", 10+40)

	half := fmt.Sprintf("0-9 ---p 0 00:00 0 [rollup]\nPss: 99 kB\nPss_Anon:   %d kB\n", 20*page/1024)
	if err := os.WriteFile(filepath.Join(dir, "13", "smaps_rollup"), []byte(half), 0o644); err != nil {
		t.Fatal(err)
	}
	want("one that shares half with another", 10+20)
	if got := f.look(50 * page); got != 0 {
		t.Errorf("it looked closer below the peak, and says %s", got)
	}
}

func TestMemoryText(t *testing.T) {
	for m, want := range map[Memory]string{0: "0 MB", 612_400_000: "612 MB", 999_400_000: "999 MB", 999_600_000: "1.0 GB", 1_440_000_000: "1.4 GB"} {
		if got := m.String(); got != want {
			t.Errorf("%d is %q, want %q", int64(m), got, want)
		}
	}
	line := trailer("test", evidenceKey("test", "command"), time.Second, "linux/amd64")
	if got := afterMemory(line, 0); got != line {
		t.Errorf("it says %q without knowing", got)
	}
	got := parseTrailers(afterMuted(afterFailures(afterMemory(line, 1_440_300_000), 1), []string{"a:b"}))
	if len(got) != 1 || got[0].memory != 1_440_000_000 || got[0].failed != 1 || got[0].on != "linux/amd64" {
		t.Errorf("read back %+v", got)
	}
	for _, bad := range []string{"", "MB", "12", "-3MB", "1.4GB", "99999999999999999999MB"} {
		if got := readMemory(bad); got != 0 {
			t.Errorf("read %q as %s", bad, got)
		}
	}
}

func TestMemoryStaysWithAPass(t *testing.T) {
	saved := progressOf(&attempt{tree: "tree"})
	saved.keep("k", pastPass{took: time.Second, on: "linux/amd64", memory: 5 * megabyte})
	if p := saved.pass("k"); p.memory != 5*megabyte || p.took != time.Second || p.on != "linux/amd64" {
		t.Errorf("read back %+v", p)
	}
	was := CheckStatus{Name: "test", State: CheckStateRunning}
	e, _ := checkEvent(was, CheckStatus{Name: "test", State: CheckStatePassed, Seconds: 60, Memory: 5 * megabyte})
	if c, _ := e.CheckStatus(); c.Memory != 5*megabyte {
		t.Errorf("the event has %+v", c)
	}
	h := []Event{{Kind: CheckPassed, Stage: "soak", Check: "soak", Seconds: 60, Memory: e.Memory, Time: time.Now()}}
	if later := laterChecks([]Stage{{Name: "soak", Checks: []string{"soak"}}}, h, time.Now().Add(-time.Hour)); later[0].Runs[0].Memory != 5*megabyte {
		t.Errorf("the history has %+v", later)
	}
}

// Each copy of a shell has all that it held, but the system keeps that only once.
func TestMemoryOfCopies(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("trib only knows this on Linux")
	}
	users := map[string]*syscall.Credential{"this user": nil}
	if os.Getuid() == 0 {
		users["another user"] = &syscall.Credential{Uid: 65534, Gid: 65534}
	}
	for name, who := range users {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command("sh", "-c", `x=$(head -c 40000000 /dev/zero | tr '\0' a); for i in 1 2 3 4; do (sleep 1; :) & done; wait; echo "${#x}"`)
			cmd.Dir = "/"
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Credential: who}
			_, got, err := finish(context.Background(), cmd)
			if err != nil {
				t.Fatal(err)
			}
			if got < 40*megabyte || got > 140*megabyte {
				t.Errorf("five shells with the same 40 MB needed %s", got)
			}
		})
	}
}
