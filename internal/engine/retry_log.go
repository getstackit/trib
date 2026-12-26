package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// LocalRetries keeps the attempts for one check of staged files, including
// comparisons with the base. Its output stays in the local Git directory.
type LocalRetries struct {
	Time      time.Time      `json:"time"`
	Target    string         `json:"target"`
	Candidate string         `json:"candidate"` // temporary commit of the staged tree
	Base      string         `json:"base"`
	Key       EvidenceKey    `json:"key"`
	Check     string         `json:"check"`
	On        Platform       `json:"on"`
	Attempts  []LocalAttempt `json:"attempts"`
}

type LocalAttempt struct {
	Time    time.Time `json:"time"`
	Base    bool      `json:"base,omitempty"`
	Passed  bool      `json:"passed"`
	Timeout bool      `json:"timeout,omitempty"`
	Seconds float64   `json:"seconds"`
	Tests   []string  `json:"tests,omitempty"`
	Output  string    `json:"output,omitempty"`
}

func (r *LocalRetries) record(commit string, tests *Tests, took time.Duration, passed, late bool, said lastWords) {
	a := LocalAttempt{Time: time.Now().UTC(), Base: commit == r.Base, Passed: passed, Timeout: late, Seconds: milli(took.Seconds())}
	if !passed {
		a.Tests = testNames(tests.failed())
		a.Output = tail(failureOf(tests, string(said.end)))
	}
	r.Attempts = append(r.Attempts, a)
}

const retryLogBytes = 4 << 20

// Only failures start a record. Concurrent worktrees share the log. Readers
// tolerate an interrupted append and never use these observations as proof.
func (r Repo) saveRetries(history *LocalRetries) error {
	if len(history.Attempts) == 0 || history.Attempts[0].Passed {
		return nil
	}
	data, err := json.Marshal(history)
	if err != nil {
		return err
	}
	path, err := r.ownFile("retries")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size()+int64(len(data))+1 > retryLogBytes {
		keep := make([]byte, retryLogBytes/2)
		if _, err = f.ReadAt(keep, info.Size()-int64(len(keep))); err != nil {
			return err
		}
		_, rest, _ := bytes.Cut(keep, []byte{'\n'})
		if err = f.Truncate(0); err != nil {
			return err
		}
		if _, err = f.Write(rest); err != nil {
			return err
		}
	}
	_, err = f.Write(append(data, '\n'))
	return err
}

func (r Repo) localRetries(branch string, since time.Time) ([]LocalRetries, error) {
	path, err := r.ownFile("retries")
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, retryLogBytes))
	if err != nil {
		return nil, err
	}
	var all []LocalRetries
	for line := range bytes.Lines(data) {
		var h LocalRetries
		if json.Unmarshal(line, &h) == nil && h.Target == branch && !h.Time.Before(since) && len(h.Attempts) > 0 {
			all = append(all, h)
		}
	}
	return all, nil
}
