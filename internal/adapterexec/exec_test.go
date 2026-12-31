package adapterexec

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func script(t *testing.T, body string) Command {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "adapter")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	return Command{Dir: dir, Program: path, Limit: 5 * time.Second, Grace: 100 * time.Millisecond}
}

func TestIndependentOutputLimits(t *testing.T) {
	const reply = `{"passed":true}`
	for _, pipe := range []string{"stdout", "stderr", "neither"} {
		t.Run(pipe, func(t *testing.T) {
			cmd := Command{Limit: time.Second, Program: "simulated"}
			data, failed := cmd.run(t.Context(), nil, func(c *exec.Cmd) error {
				for _, w := range []io.Writer{c.Stdout, c.Stderr} {
					if _, err := io.WriteString(w, reply); err != nil {
						t.Fatal(err)
					}
				}
				// Even an otherwise valid reply followed by whitespace
				// cannot be accepted after either pipe exceeds its limit.
				if pipe == "stdout" {
					io.WriteString(c.Stdout, " ")
				}
				if pipe == "stderr" {
					io.WriteString(c.Stderr, " ")
				}
				return nil
			}, len(reply))
			if pipe == "neither" {
				if failed != nil || string(data) != reply {
					t.Fatalf("at limit: %q %+v", data, failed)
				}
			} else if data != nil || failed == nil || failed.TimedOut || failed.Stderr != "" || !strings.Contains(failed.Err.Error(), pipe+" exceeded") {
				t.Fatalf("overflow: %q %+v", data, failed)
			}
		})
	}
}

func TestOverflowStopsProgram(t *testing.T) {
	// Closing the pipe alone won't stop the program.
	cmd := script(t, `trap '' TERM PIPE
echo '{"passed":true}'
printf '%4096s' x >&2
exec sleep 10`)
	var log bytes.Buffer
	cmd.Log = &log
	data, failed := cmd.run(t.Context(), nil, (*exec.Cmd).Run, 256)
	if data != nil || failed == nil || failed.TimedOut || !strings.Contains(failed.Err.Error(), "stderr exceeded") || log.Len() > 256 {
		t.Fatalf("log %d, data %s, failure %+v", log.Len(), data, failed)
	}
}

func TestDiagnosticTail(t *testing.T) {
	cmd := Command{Limit: time.Second, Program: "simulated"}
	data, failed := cmd.Run(t.Context(), nil, func(c *exec.Cmd) error {
		io.WriteString(c.Stderr, "old"+strings.Repeat("x", 10000))
		io.WriteString(c.Stderr, " final message\n")
		return errors.New("failed")
	})
	if data != nil || failed == nil || len(failed.Stderr) > 8192 || !strings.HasSuffix(failed.Stderr, "final message") {
		t.Fatalf("failure: %+v", failed)
	}
}

func TestTimeoutKillsDescendants(t *testing.T) {
	// Only the child keeps descriptor 3. EOF proves it has exited, even
	// on systems where an orphan remains visible as a zombie.
	cmd := script(t, `trap 'echo stopped > term; echo true; exit 0' TERM
(trap '' TERM; exec sleep 15) </dev/null >/dev/null 2>&1 &
exec 3>&-
wait`)
	cmd.Limit = 500 * time.Millisecond
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	data, failed := cmd.Run(t.Context(), nil, func(c *exec.Cmd) error {
		c.ExtraFiles = []*os.File{write}
		if err := c.Start(); err != nil {
			return err
		}
		write.Close()
		return c.Wait()
	})
	if data != nil || failed == nil || !failed.TimedOut || !errors.Is(failed.Err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %q %+v", data, failed)
	}
	if _, err := os.Stat(filepath.Join(cmd.Dir, "term")); err != nil {
		t.Fatal("leader did not receive TERM", err)
	}
	if err := read.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := read.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("child still holds pipe: %v", err)
	}
}

func TestCancelReachesChild(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := script(t, `sh -c 'trap "echo stopped > child; exit 0" TERM; echo ready >&2; while :; do sleep 0.1; done' &
wait`)
	cmd.Grace = 2 * time.Second
	cmd.Log = signalWriter(cancel)
	_, failed := cmd.Run(ctx, nil, (*exec.Cmd).Run)
	if failed == nil || !errors.Is(failed.Err, context.Canceled) || failed.TimedOut {
		t.Fatalf("cancel: %+v", failed)
	}
	if _, err := os.Stat(filepath.Join(cmd.Dir, "child")); err != nil {
		t.Fatal("child did not receive TERM", err)
	}
}

type signalWriter func()

func (w signalWriter) Write(p []byte) (int, error) { w(); return len(p), nil }
