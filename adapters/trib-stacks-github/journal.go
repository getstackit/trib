package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

// The client saves the preview before it asks us to prepare. Record confirmed
// GitHub writes separately so an interrupted client can resume or abort safely.
type journal struct {
	path    string
	lock    *os.File
	changes struct {
		Bases  map[int]bool
		Stacks map[int]bool
	}
}

func openJournal(ctx context.Context, repo github.Repo, target string, p adapter.StackPlan) (*journal, error) {
	raw, err := exec.CommandContext(ctx, "git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return nil, fmt.Errorf("finding the Git directory for stack preparation: %w", err)
	}
	dir := filepath.Join(strings.TrimSpace(string(raw)), "trib-github-stacks")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	identity, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	name := fmt.Sprintf("%x.json", sha256.Sum256([]byte(repo.API+"\x00"+target+"\x00"+string(identity))))
	j := &journal{path: filepath.Join(dir, name)}
	j.lock, err = os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(j.lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		j.close()
		return nil, fmt.Errorf("locking GitHub stack preparation in this clone: %w", err)
	}
	data, err := os.ReadFile(j.path)
	if err == nil {
		err = json.Unmarshal(data, &j.changes)
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		j.close()
		return nil, err
	}
	j.initChanges()
	return j, nil
}

func (j *journal) initChanges() {
	if j.changes.Bases == nil {
		j.changes.Bases = map[int]bool{}
	}
	if j.changes.Stacks == nil {
		j.changes.Stacks = map[int]bool{}
	}
}

func (j *journal) close() {
	j.lock.Close()
}

func (j *journal) save() error {
	data, err := json.Marshal(j.changes)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(j.path), ".changes-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, write := f.Write(data)
	if err := errors.Join(write, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), j.path)
}

func (j *journal) clear() error {
	err := os.Remove(j.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
