// Command watcher checks the public heartbeat of the deployed main watcher.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/protocol"
)

const retry = 75

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: watcher PAGE_VERSION")
		os.Exit(2)
	}
	code, err := check("https://github.com/getstackit/trib.git", os.Args[1], time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}

func check(remote, version string, now time.Time) (int, error) {
	// A worker's checkout can lack the report or have a stale one.
	dir, err := os.MkdirTemp("", "heartbeat-")
	if err != nil {
		return 1, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	git := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Stderr = os.Stderr
		return cmd.Output()
	}
	if _, err := git("init", "--bare", "-q"); err != nil {
		return 1, err
	}
	if _, err := git("fetch", "-q", "--no-tags", remote, protocol.Workers+"main"); err != nil {
		return retry, fmt.Errorf("fetch heartbeat: %w", err)
	}
	data, err := git("show", "FETCH_HEAD:report.json")
	if err != nil {
		return 1, err
	}
	var w engine.Worker
	if err := json.Unmarshal(data, &w); err != nil {
		return 1, err
	}
	switch {
	case version == "" || w.Version != version:
		return retry, errors.New("waiting for the watcher to run the same version as the page")
	case w.OnlyChecks:
		return 1, errors.New("the watcher is running without landing enabled")
	case now.Sub(w.Updated) > 3*time.Minute:
		return 1, errors.New("the watcher has not reported in three minutes")
	}
	return 0, nil
}
