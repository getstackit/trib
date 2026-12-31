// Package adapterexec runs an adapter process with the environment its caller provides.
package adapterexec

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/getstackit/trib/adapter"
)

// Ask encodes a question and checks the adapter's answer.
func Ask(name string, question any, answer adapter.Answer, run func([]byte) ([]byte, error)) error {
	input, err := json.Marshal(question)
	if err != nil {
		return err
	}
	output, err := run(input)
	if err != nil {
		return err
	}
	if err := adapter.Read(output, answer); err != nil {
		return fmt.Errorf("%s gave an answer that isn't right: %w", name, err)
	}
	return nil
}

// Command describes the adapter and the environment chosen by the caller.
type Command struct {
	Program string
	Dir     string
	Env     []string
	Limit   time.Duration
	Grace   time.Duration // time after SIGTERM, defaults to one second
	Log     io.Writer     // stream worker stderr here instead of returning diagnostics
}

// Failure preserves the details the caller uses to report a failed run.
type Failure struct {
	Err      error
	Stderr   string
	TimedOut bool
}

// Each output pipe has its own budget. A reply that exceeds it is never
// decoded, even when the bytes received so far form a complete answer.
const maxOutput = 64 << 20

// Run sends input to the adapter and returns its stdout. The engine supplies
// its own process runner in simulations.
func (c Command) Run(ctx context.Context, input []byte, run func(*exec.Cmd) error) ([]byte, *Failure) {
	return c.run(ctx, input, run, maxOutput)
}

func (c Command) run(ctx context.Context, input []byte, run func(*exec.Cmd) error, limit int) ([]byte, *Failure) {
	deadline, cancel := context.WithTimeout(ctx, c.Limit)
	defer cancel()
	ctx, stop := context.WithCancelCause(deadline)
	defer stop(nil)

	cmd := exec.CommandContext(ctx, c.Program)
	cmd.Dir, cmd.Env, cmd.WaitDelay = c.Dir, c.Env, c.Grace
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = time.Second
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	var stdout bytes.Buffer
	var stderr diagnostic
	if c.Log == nil {
		c.Log = &stderr
	}
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = &stream{dst: &stdout, name: "stdout", limit: limit, stop: stop}
	cmd.Stderr = &stream{dst: c.Log, name: "stderr", limit: limit, stop: stop}
	err := run(cmd)
	// A signal or exit status must not mask overflow, cancellation or a
	// deadline. This also rejects a reply from a TERM handler that exits 0.
	cause := context.Cause(ctx)
	if cause != nil {
		err = cause
	}
	if err == nil {
		return stdout.Bytes(), nil
	}
	// WaitDelay only kills the leader. Its children can outlive it even
	// after closing both pipes. Never signal a simulated or unstarted cmd.
	if cmd.Process != nil {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	f := &Failure{Err: err, TimedOut: ctx.Err() == context.DeadlineExceeded}
	if cause == nil {
		f.Stderr = strings.TrimSpace(string(stderr))
	}
	return nil, f
}

// stream cancels immediately instead of just closing the pipe: an adapter
// may ignore a failed write and continue working until its full deadline.
type stream struct {
	dst            io.Writer
	name           string
	limit, written int
	stop           context.CancelCauseFunc
}

func (s *stream) Write(p []byte) (int, error) {
	if len(p) > s.limit-s.written {
		err := fmt.Errorf("%s exceeded the output limit of %d bytes", s.name, s.limit)
		s.stop(err)
		return 0, err
	}
	s.written += len(p)
	n, err := s.dst.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err != nil {
		s.stop(err)
	}
	return n, err
}

// Keep only the tail for diagnostics, even on a successful invocation.
type diagnostic []byte

func (d *diagnostic) Write(p []byte) (int, error) {
	const keep = 8 << 10
	*d = append(*d, p[max(0, len(p)-keep):]...)
	if extra := len(*d) - keep; extra > 0 {
		*d = append((*d)[:0], (*d)[extra:]...)
	}
	return len(p), nil
}
