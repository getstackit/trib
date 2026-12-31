// Command trib-workers-local starts and stops workers for trib on this machine, each as a
// process with a repository of its own. TRIB_ADAPTER_LOCAL_WORKER is the command for one,
// such as "trib work -for http://localhost:7338 -take fast=2".
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/getstackit/trib/adapter"
)

const commandVariable = adapter.PrivatePrefix + "LOCAL_WORKER"

func main() { adapter.Workers(workers) }

func workers(ctx context.Context, q adapter.WorkersRequest) (a adapter.WorkersAnswer, err error) {
	command := os.Getenv(commandVariable)
	if command == "" {
		return a, fmt.Errorf("set %s to the command for a worker, such as trib work -for http://localhost:7338", commandVariable)
	}
	if _, err := exec.LookPath("ps"); err != nil {
		return a, fmt.Errorf("checking local workers needs ps: %w", err)
	}
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return a, fmt.Errorf("finding the repository: %w", err)
	}
	home := filepath.Join(strings.TrimSpace(string(out)), "trib-workers")
	if err := os.MkdirAll(home, 0o755); err != nil {
		return a, err
	}
	// Two trib watch can ask at once while one replaces the other.
	lock, err := os.OpenFile(filepath.Join(home, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return a, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return a, err
	}

	// The first ones stay, so that the same repositories are used again.
	known, err := filepath.Glob(filepath.Join(home, "*.pid"))
	if err != nil {
		return a, err
	}
	for _, file := range known {
		n, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(file), ".pid"))
		if err != nil || n < q.Want {
			continue
		}
		pid, err := running(ctx, file)
		if err != nil {
			return a, err
		}
		if pid > 0 {
			// It doesn't get to finish what it runs, because the next one uses the same directory.
			if err := syscall.Kill(pid, syscall.SIGINT); err != nil && !errors.Is(err, syscall.ESRCH) {
				return a, fmt.Errorf("stopping worker %d: %w", n, err)
			}
		}
		os.Remove(file)
	}
	for n := range q.Want {
		file := filepath.Join(home, fmt.Sprintf("%d.pid", n))
		pid, err := running(ctx, file)
		if err != nil {
			return a, err
		}
		if pid == 0 {
			if err := start(ctx, filepath.Join(home, strconv.Itoa(n)), file, command); err != nil {
				return a, fmt.Errorf("starting worker %d: %w", n, err)
			}
		}
		a.Have++
	}
	return a, nil
}

// start leaves a worker running after this process ends.
func start(ctx context.Context, dir, file, command string) error {
	if out, err := exec.CommandContext(ctx, "git", "init", "--quiet", dir).CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	log, err := os.Create(dir + ".log")
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command("sh", "-c", "exec "+command)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	when, err := started(ctx, cmd.Process.Pid)
	if err == nil && when == "" {
		err = errors.New("worker exited during startup")
	}
	if err == nil {
		err = os.WriteFile(file, []byte(fmt.Sprintf("%d %s", cmd.Process.Pid, when)), 0o600)
	}
	if err != nil {
		// Don't leave a worker that the next request can't identify.
		cmd.Process.Kill()
		cmd.Wait()
	}
	return err
}

// running distinguishes a dead worker from one whose identity we can't check.
// Starting a replacement for the latter would leave two in the same repository.
func running(ctx context.Context, file string) (int, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	number, when, _ := strings.Cut(string(data), " ")
	pid, err := strconv.Atoi(number)
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("invalid worker PID in %s", file)
	}
	now, err := started(ctx, pid)
	if err != nil || now == "" {
		return 0, err
	}
	if when == "" {
		return 0, fmt.Errorf("missing worker start time in %s", file)
	}
	if now != when {
		return 0, nil // the system has reused the PID
	}
	return pid, nil
}

// started returns no time for a dead process. A failed ps alone can't establish that.
func started(ctx context.Context, pid int) (string, error) {
	out, err := exec.CommandContext(ctx, "ps", "-o", "stat=,lstart=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return "", nil
		}
		return "", fmt.Errorf("checking worker %d: %w", pid, err)
	}
	state, when, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	if strings.HasPrefix(state, "Z") {
		return "", nil
	}
	if strings.TrimSpace(when) == "" {
		return "", fmt.Errorf("ps gave no start time for worker %d", pid)
	}
	return strings.TrimSpace(when), nil
}
