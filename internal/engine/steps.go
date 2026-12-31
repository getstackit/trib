package engine

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// trib commit runs its checks in a process of their own, so that they outlive it. That
// lets it show a failure as soon as there is one, and stop waiting before they are done.
// The same command run again finds them and goes on from there.
//
// There is one such process per checkout. It holds a lock with its id in it, and writes
// what happens to a log, which the command that waits for it reads.

// abandoned is how long checks go on when nobody waits for them.
const abandoned = 30 * time.Minute

const ErrChecking PendingError = "the checks are still running, so nothing was committed yet"

// progress is the JSON format shared with earlier commit processes.
// Only the writer and reader deal in the separate flags.
type progress struct {
	ID       string   `json:"id,omitempty"`     // the first line: what is being checked
	Text     string   `json:"text,omitempty"`   // to print
	Failed   string   `json:"failed,omitempty"` // a check that failed, even if it will be made sure of
	Sure     bool     `json:"sure,omitempty"`   // that is done
	Done     bool     `json:"done,omitempty"`   // the last line, with one of the next three
	Trailers []string `json:"trailers,omitempty"`
	Broken   bool     `json:"broken,omitempty"` // checks failed
	Error    string   `json:"error,omitempty"`  // there was no answer
}

type logEntry interface{ line() progress }

type checkHeader string
type checkOutput string
type checkNotice struct {
	failed string
	sure   bool
}

func (h checkHeader) line() progress { return progress{ID: string(h)} }
func (o checkOutput) line() progress { return progress{Text: string(o)} }
func (n checkNotice) line() progress { return progress{Failed: n.failed, Sure: n.sure} }

// A failure notice may be followed by more checks. Only the final entry
// can supply evidence, and only a pass supplies it.
type checkEnd interface {
	logEntry
	result() ([]string, error)
}

type checksPassed []string
type checksFailed struct{}
type checksError string

func (p checksPassed) line() progress            { return progress{Done: true, Trailers: p} }
func (checksFailed) line() progress              { return progress{Done: true, Broken: true} }
func (e checksError) line() progress             { return progress{Done: true, Error: string(e)} }
func (p checksPassed) result() ([]string, error) { return p, nil }
func (checksFailed) result() ([]string, error)   { return nil, ErrChecksFailed }
func (e checksError) result() ([]string, error)  { return nil, errors.New(string(e)) }

func endChecks(trailers []string, err error) checkEnd {
	switch {
	case errors.Is(err, ErrChecksFailed):
		return checksFailed{}
	case err != nil:
		return checksError(cmp.Or(err.Error(), "checks ended without an answer"))
	default:
		return checksPassed(trailers)
	}
}

func readProgress(data []byte) (logEntry, error) {
	var p progress
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	switch {
	case p.Done:
		// Older writers could include partial trailers on failure. Ignore them.
		if p.ID != "" || p.Failed != "" || p.Text != "" || p.Sure || p.Broken && p.Error != "" {
			break
		}
		if p.Broken {
			return checksFailed{}, nil
		}
		if p.Error != "" {
			return checksError(p.Error), nil
		}
		return checksPassed(p.Trailers), nil
	case p.Broken || p.Error != "" || p.Trailers != nil:
		break
	case p.ID != "" && p.Text == "" && p.Failed == "" && !p.Sure:
		return checkHeader(p.ID), nil
	case p.Failed != "" && p.ID == "" && p.Text == "":
		return checkNotice{p.Failed, p.Sure}, nil
	case p.ID == "" && p.Failed == "" && !p.Sure:
		return checkOutput(p.Text), nil
	}
	return nil, errors.New("invalid commit progress entry")
}

func startsChecks(data []byte, id string) bool {
	entry, err := readProgress(data)
	return err == nil && entry == checkHeader(id)
}

// steps is where the process that checks a checkout's staged files leaves its traces.
type steps struct{ lock, log string }

func (r Repo) steps() (steps, error) {
	dir, err := r.git("rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return steps{}, err
	}
	dir = filepath.Join(dir, "trib")
	return steps{filepath.Join(dir, "commit.lock"), filepath.Join(dir, "commit.log")}, os.MkdirAll(dir, 0o755)
}

// id tells the checks of one attempt to commit from those of another.
func (s *staged) id(clean bool) string {
	data := fmt.Appendf(nil, "%s %s %s %t %v", s.tree, s.head, s.stage.Name, clean, s.stage.Checks)
	sum := sha256.Sum256(append(data, s.private...))
	return fmt.Sprintf("%x", sum[:8])
}

// running says what is being checked now, and by which process. Both are zero if
// nothing is.
func (s steps) running() (id string, pid int, err error) {
	for range 100 {
		f, err := os.OpenFile(s.lock, os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			return "", 0, err
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
		if err == nil {
			f.Close()
			return "", 0, nil
		}
		data, readErr := io.ReadAll(f)
		f.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return "", 0, err
		} else if readErr != nil {
			return "", 0, readErr
		}
		if fields := strings.Fields(string(data)); len(fields) == 2 {
			pid, err := strconv.Atoi(fields[1])
			return fields[0], pid, err
		}
		time.Sleep(20 * time.Millisecond) // it is about to say
	}
	return "", 0, errors.New("another trib commit is starting in this checkout and doesn't get anywhere")
}

// stop ends the checks that are running, and waits until they are gone.
func (s steps) stop() error {
	for i := range 200 {
		_, pid, err := s.running()
		if err != nil || pid == 0 {
			return err
		}
		if i == 0 {
			syscall.Kill(pid, syscall.SIGTERM)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("the checks of an earlier trib commit don't stop")
}

// CheckStaged is the process that runs the checks. Its only output is the log.
func (t *Trib) CheckStaged(ctx context.Context, opts CommitOptions) error {
	at, err := t.repo.steps()
	if err != nil {
		return err
	}
	s, err := t.staging(opts)
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(at.lock, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	for i := 0; ; i++ {
		// Whoever looks at the lock holds it for a moment.
		if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			break
		} else if !errors.Is(err, syscall.EWOULDBLOCK) || i == 100 {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Someone may still be reading the last log, so this is another file.
	tmp := at.log + ".new"
	log, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer log.Close()
	out := json.NewEncoder(log)
	id := s.id(t.clean)
	if err := out.Encode(checkHeader(id).line()); err != nil {
		return err
	}
	if err := os.Rename(tmp, at.log); err != nil {
		return err
	}
	if err := lock.Truncate(0); err != nil {
		return err
	}
	if _, err := lock.WriteAt(fmt.Appendf(nil, "%s %d\n", id, os.Getpid()), 0); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
			if info, err := lock.Stat(); err == nil && time.Since(info.ModTime()) > abandoned {
				cancel()
			}
		}
	}()
	// Running queued code locally needs an explicit choice in this clone.
	if opts.Shadow && !t.clean && s.target != "" && len(s.skip) == 0 && s.stage.Name == s.config.Stages[0].Name {
		if name, err := t.repo.git("config", "--local", "--get", "trib.predict"); err == nil {
			s.predict = name
		}
	}
	onFailure := func(check string, sure bool) { out.Encode(checkNotice{check, sure}.line()) }
	trailers, err := t.checkStaged(ctx, s, logged{out}, onFailure)
	return out.Encode(endChecks(trailers, err).line())
}

// logged writes to the log what is meant for the screen. An encoder makes one write per
// line, and runChecks prints and reports failures under one lock.
type logged struct{ out *json.Encoder }

func (l logged) Write(p []byte) (int, error) { return len(p), l.out.Encode(checkOutput(p).line()) }

// CommitInSteps is Commit with the checks in another process, which start makes. It
// returns as soon as a check has failed, or after limit if that isn't 0.
func (t *Trib) CommitInSteps(ctx context.Context, opts CommitOptions, gitArgs []string, limit time.Duration, start func() *exec.Cmd) error {
	s, err := t.staging(opts)
	if err != nil {
		return err
	}
	if s.private != "" {
		opts.Target, opts.Shadow = "", false
	}
	at, err := t.repo.steps()
	if err != nil {
		return err
	}
	id := s.id(t.clean)
	now, _, err := at.running()
	if err != nil {
		return err
	}
	again := now == id
	if now != "" && now != id {
		fmt.Fprintln(t.out, "the staged files changed, so the checks of the ones before are stopped")
		if err := at.stop(); err != nil {
			return err
		}
	}
	if now == "" {
		// They may have finished while nobody was waiting.
		again = at.finished(id)
	}
	var predictions map[string]prediction
	if !again {
		os.Remove(at.log)
		os.Remove(at.log + ".shadow")
		cmd := start()
		cmd.Dir = t.repo.Dir
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			fmt.Fprintf(t.out, "couldn't start the checks by themselves, so they stop if this does: %v\n", err)
			return t.Commit(ctx, opts, gitArgs)
		}
		ended := make(chan struct{})
		go func() {
			cmd.Wait()
			close(ended)
		}()
		// The checks have begun, so looking for conflicts holds nothing up.
		if opts.Target != "" {
			var stuck bool
			predictions, stuck = t.warnBeforeCommit(ctx, s, opts.Target, opts.Shadow)
			if stuck {
				// It may not have the lock yet, so this can't look for it there.
				cmd.Process.Signal(syscall.SIGTERM)
				select {
				case <-ended:
				case <-time.After(10 * time.Second):
					return errors.New("the checks don't stop, though the work conflicts with " + opts.Target)
				}
				os.Remove(at.log) // the next try looks for conflicts again
				fmt.Fprintf(t.out, "stopped the checks, so nothing was committed: they have to run again once that is settled. "+
					"Commit with git commit, then merge %s/%s or restack, settle the conflicts, and run trib commit on the result. "+
					"If the work is for another branch, name that with -ref\n", remoteName, opts.Target)
				return ErrConflicts
			}
			t.announceCommit(ctx, s, opts)
			if len(predictions) > 0 {
				at.savePredictions(id, opts.Target, s.preview, predictions)
			}
		}
	}
	if opts.Target != "" {
		defer t.listen(ctx, opts.Target)()
	}
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	defer signal.Stop(interrupted)
	if limit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	last, err := t.follow(ctx, at, id, again)
	if err != nil {
		if ctx.Err() == nil || errors.Is(err, ErrChecksFailed) {
			return err
		}
		select {
		case <-interrupted:
			// Someone doesn't want them. Anything else that stops this may be a limit on
			// how long a command can take.
			if now, _, _ := at.running(); now == id {
				at.stop()
			}
			return errors.New("stopped the checks, so nothing was committed; those that passed won't run again for the same files")
		case <-time.After(50 * time.Millisecond):
		}
		fmt.Fprintln(t.out, "stopped waiting, but the checks go on; to wait for them and commit, run the same command again")
		return ErrChecking
	}
	os.Remove(at.log)
	trailers, err := last.result()
	if err != nil {
		return err
	}
	if opts.Shadow {
		if again {
			predictions = at.loadPredictions(id, opts.Target).Checks
		}
		trailers = appendPredictions(trailers, predictions)
	}
	return t.commitStaged(s, trailers, gitArgs)
}

// finished says whether a matching log has a complete answer.
func (s steps) finished(id string) bool {
	data, err := os.ReadFile(s.log)
	if err != nil {
		return false
	}
	first, _, _ := strings.Cut(string(data), "\n")
	if !startsChecks([]byte(first), id) {
		return false
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	entry, err := readProgress([]byte(lines[len(lines)-1]))
	_, done := entry.(checkEnd)
	return err == nil && done
}

// follow prints the log with that id until it ends, and returns its last line. Unless
// it is read again, it stops at the first failure.
func (t *Trib) follow(ctx context.Context, at steps, id string, again bool) (checkEnd, error) {
	var log *os.File
	var lines *bufio.Reader
	defer func() {
		if log != nil {
			log.Close()
		}
	}()
	var part []byte // of a line that isn't complete yet
	var failed []string
	sure := map[string]bool{}
	var since time.Time
	gone, began, looked := false, time.Now(), time.Now()
	for {
		if log == nil {
			if f, err := os.Open(at.log); err == nil {
				r := bufio.NewReader(f)
				line, _ := r.ReadBytes('\n')
				if startsChecks(line, id) {
					log, lines = f, r
				} else {
					f.Close()
				}
			}
		}
		for log != nil {
			line, err := lines.ReadBytes('\n')
			part = append(part, line...)
			if err != nil {
				break
			}
			entry, err := readProgress(part)
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", at.log, err)
			}
			part = nil
			switch p := entry.(type) {
			case checkOutput:
				fmt.Fprint(t.out, p)
			case checkEnd:
				return p, nil
			case checkHeader:
				return nil, fmt.Errorf("another check started in %s", at.log)
			case checkNotice:
				if again {
					continue
				}
				if len(failed) == 0 {
					since = time.Now()
				}
				if !slices.Contains(failed, p.failed) {
					failed = append(failed, p.failed)
				}
				sure[p.failed] = p.sure
			}
		}
		// The rest may be about to end too.
		if len(failed) > 0 && time.Since(since) > time.Second {
			all := !slices.ContainsFunc(failed, func(check string) bool { return !sure[check] })
			names := strings.Join(failed, ", ")
			if all {
				fmt.Fprintf(t.out, "%s failed, so nothing was committed. Run the same command again to see how the other checks do\n", names)
			} else {
				fmt.Fprintf(t.out, "%s failed, so nothing was committed yet. trib goes on by itself: it runs that again, and if it fails again, also without your change. If you see what is wrong, mend it. If not, run the same command again to hear whether your change is why\n", names)
			}
			return nil, ErrChecksFailed
		}
		if gone {
			return nil, errors.New("the checks stopped without an answer; run it again to go on with the rest")
		}
		if time.Since(looked) > 2*time.Second {
			looked = time.Now()
			os.Chtimes(at.lock, looked, looked) // someone is waiting
			now, _, err := at.running()
			if err != nil {
				return nil, err
			}
			// It may just have written its last line, or still be starting.
			gone = now != id && (log != nil || time.Since(began) > 30*time.Second)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}
