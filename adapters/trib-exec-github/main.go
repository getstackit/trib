// Command trib-exec-github runs checks and steps on GitHub Actions, for trib watch. It starts
// a workflow of the repository, waits for the step that runs the check, and says how that went.
//
// It uses the login of trib-forge-github, which needs to write actions.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

const (
	// workflow is the file in .github/workflows, on the branch that trib watches.
	workflow = "trib-run.yml"
	// step is the one that runs the command. Only that can fail a check.
	step = "Run"
	// mark is what that step prints first, since GitHub's log doesn't say where a step begins.
	mark = "trib: the job starts here"
	// untold is how a check exits if it can't tell.
	untold = 75
	// mostLog is how much of the log goes to trib, from its end.
	mostLog = 256 << 10
)

func main() {
	adapter.Exec(func(ctx context.Context, q adapter.ExecRequest) (adapter.ExecAnswer, error) {
		r, err := github.Open(ctx, q.Remote)
		if err != nil {
			return adapter.ExecAnswer{}, err
		}
		b := build{Repo: r, log: os.Stderr, every: 5 * time.Second, slower: 10 * time.Second, patience: 5 * time.Minute, trouble: time.Minute}
		return b.run(ctx, q)
	})
}

type build struct {
	github.Repo
	log io.Writer
	// every is how often it looks, and slower that after two minutes. GitHub allows 5,000
	// requests an hour for everything that trib does in a repository.
	every, slower time.Duration
	patience      time.Duration // how long it waits for a machine
	trouble       time.Duration // how long GitHub can fail to answer, and how long it can take to finish
}

type job struct {
	ID         int64
	Status     string
	Conclusion string
	Created    time.Time `json:"created_at"`
	Started    time.Time `json:"started_at"`
	Labels     []string
	Steps      []part
}

type part struct {
	Name       string
	Status     string
	Conclusion string
	Started    time.Time `json:"started_at"`
	Completed  time.Time `json:"completed_at"`
}

const completed = "completed"

func (j job) check() (part, bool) {
	i := slices.IndexFunc(j.Steps, func(p part) bool { return p.Name == step })
	if i < 0 {
		return part{}, false
	}
	return j.Steps[i], true
}

func (b build) run(ctx context.Context, q adapter.ExecRequest) (a adapter.ExecAnswer, err error) {
	var run struct {
		ID  int64  `json:"workflow_run_id"`
		URL string `json:"html_url"`
	}
	if q.Kind != "check" && q.Kind != "step" {
		return a, errors.New("expected a check or step")
	}
	inputs := map[string]string{"kind": q.Kind, "stage": q.Stage, "secret_names": strings.Join(q.Secrets, ","), "check": q.Check, "commit": q.Commit, "command": q.Command, "began": q.Began, "fresh": strconv.FormatBool(q.Fresh)}
	// If trib stopped it right here, nobody would know which run to cancel.
	err = b.Send(context.WithoutCancel(ctx), http.MethodPost, "/actions/workflows/"+workflow+"/dispatches",
		map[string]any{"ref": q.Target, "inputs": inputs, "return_run_details": true}, &run)
	switch {
	case errors.Is(err, github.ErrNotFound):
		return a, fmt.Errorf("there is no .github/workflows/%s on the repository's default branch, or the login can't see it: %w", workflow, err)
	case errors.Is(err, github.ErrForbidden):
		return a, fmt.Errorf("the login needs write access to actions: %w", err)
	case err != nil:
		return a, fmt.Errorf("starting %s: %w", workflow, err)
	case run.ID == 0:
		return a, errors.New("GitHub didn't say which run it started")
	}
	fmt.Fprintf(b.log, "It runs on GitHub Actions: %s\n", run.URL)
	at := fmt.Sprintf("/actions/runs/%d", run.ID)
	over := false
	stop := func() {
		if !over {
			over = true
			b.cancel(ctx, at)
		}
	}
	defer stop()

	asked := time.Now()
	var began time.Time // when the command started, or when we first saw it running
	limit := time.Duration(q.Limit * float64(time.Second))
	answered := asked // when GitHub last was
	for {
		wait := b.every
		if time.Since(asked) > 2*time.Minute {
			wait = b.slower
		}
		// Check at the deadline if it comes before the next regular poll.
		if limit > 0 && !began.IsZero() {
			if left := time.Until(began.Add(limit)); left > 0 {
				wait = min(wait, left)
			}
		}
		if err := sleep(ctx, wait); err != nil {
			return a, err
		}
		j, err := b.job(ctx, at)
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, errOver) && time.Since(answered) < b.trouble {
				continue
			}
			over = errors.Is(err, errOver)
			return a, err
		}
		answered = time.Now()
		check, there := j.check()
		switch {
		case there && check.Status == completed && (check.Conclusion == "success" || check.Conclusion == "failure"):
			// What it saves for the next run is no reason to wait.
			over = true
			if q.Limit > 0 && (check.Started.IsZero() || check.Completed.Before(check.Started)) {
				return a, fmt.Errorf("GitHub didn't report valid times for the Run step, see %s", run.URL)
			}
			a = adapter.ExecAnswer{Passed: check.Conclusion == "success", On: platform(j.Labels)}
			a.Queue, a.Setup, a.Seconds = between(j.Created, j.Started), between(j.Started, check.Started), between(check.Started, check.Completed)
			// A run can cross the deadline between polls, including while GitHub is unavailable.
			if q.Limit > 0 && a.Seconds > q.Limit {
				a.Passed, a.Late = false, true
				return a, nil
			}
			if !a.Passed {
				status := b.readLog(ctx, at, j, len(q.Secrets) == 0)
				if status == 0 {
					return a, fmt.Errorf("GitHub didn't report the command's exit status, see %s", run.URL)
				}
				// Only checks can run again automatically after exit 75.
				a.Untold = status == untold
			}
			return a, nil
		case j.Status == completed:
			over = true
			return a, fmt.Errorf("%s before the check was done, see %s", ending(j), run.URL)
		case there && check.Status == "in_progress":
			if began.IsZero() {
				began = time.Now()
			}
			if !check.Started.IsZero() && check.Started.Before(began) {
				began = check.Started
			}
			if limit > 0 && time.Since(began) > limit {
				a = adapter.ExecAnswer{Late: true, On: platform(j.Labels), Queue: between(j.Created, j.Started),
					Setup: between(j.Started, check.Started), Seconds: time.Since(began).Seconds()}
				stop()
				if len(q.Secrets) == 0 {
					b.readLog(ctx, at, j, true)
				}
				return a, ctx.Err()
			}
		case j.Started.IsZero() || j.Status == "queued" || j.Status == "":
			if time.Since(asked) > b.patience {
				return a, fmt.Errorf("GitHub had no machine for it within %s", b.patience)
			}
		}
	}
}

// errOver says that the run ended without a job for the check.
var errOver = errors.New("the workflow ended without a step called " + step)

// job returns the job that has the check, or else one that isn't over. It is empty as long as there
// is none.
func (b build) job(ctx context.Context, at string) (job, error) {
	var all struct{ Jobs []job }
	if err := b.Get(ctx, at+"/jobs?per_page=100", &all); err != nil {
		return job{}, err
	}
	for _, like := range []func(job) bool{
		func(j job) bool { _, ok := j.check(); return ok },
		func(j job) bool { return j.Status != completed },
	} {
		if i := slices.IndexFunc(all.Jobs, like); i >= 0 {
			return all.Jobs[i], nil
		}
	}
	// Another may still come, unless the whole run is over. With a mistake in the workflow, it never has any.
	var run struct{ Status, Conclusion string }
	if err := b.Get(ctx, at, &run); err != nil || run.Status != completed {
		return job{}, err
	}
	if len(all.Jobs) == 0 {
		return job{}, fmt.Errorf("%w: %s", errOver, cmp.Or(run.Conclusion, "no reason given"))
	}
	return all.Jobs[0], nil
}

// ending says how a job ended that never got to the check, or not to its end.
func ending(j job) string {
	for _, p := range j.Steps {
		if p.Conclusion == "failure" {
			return fmt.Sprintf("the step %q failed", p.Name)
		}
	}
	return "the job ended as " + cmp.Or(j.Conclusion, "something unknown")
}

// cancel stops a run that nobody waits for any more.
func (b build) cancel(ctx context.Context, at string) {
	ctx, done := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer done()
	if err := b.Send(ctx, http.MethodPost, at+"/cancel", nil, nil); err != nil {
		fmt.Fprintf(b.log, "couldn't cancel the run: %v\n", err)
	}
}

// readLog finds the command's exit status, or returns 0 if it is unknown.
func (b build) readLog(ctx context.Context, at string, j job, forward bool) int {
	log, err := b.jobLog(ctx, at, j)
	if err != nil {
		if forward {
			fmt.Fprintf(b.log, "GitHub has no log of it yet: %v\n", err)
		}
		return 0
	}
	said, status := output(log)
	if forward {
		if extra := len(said) - mostLog; extra > 0 {
			said = "...\n" + said[extra:]
		}
		io.WriteString(b.log, strings.ToValidUTF8(said, "?"))
	}
	return status
}

// GitHub only has the log once the whole job is over.
func (b build) jobLog(ctx context.Context, at string, j job) (string, error) {
	for asked := time.Now(); ; {
		now, err := b.job(ctx, at)
		if err == nil && now.Status == completed {
			var log string
			if log, err = b.Text(ctx, fmt.Sprintf("/actions/jobs/%d/logs", j.ID)); err == nil {
				return log, nil
			}
		}
		if time.Since(asked) > b.trouble || sleep(ctx, b.every) != nil {
			return "", cmp.Or(err, errors.New("the job goes on"))
		}
	}
}

var (
	stamp = regexp.MustCompile(`(?m)^\x{FEFF}?\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d+Z ?`)
	exit  = regexp.MustCompile(`(?m)^##\[error\](?:Process completed with exit code (\d+)|The operation was canceled)\.$`)
)

// output cuts what the check printed out of the log of its job, and finds its exit status.
func output(log string) (said string, status int) {
	said = stamp.ReplaceAllString(strings.ReplaceAll(log, "\r\n", "\n"), "")
	// The log also has the commands of a step, so only the line by itself counts.
	_, after, started := strings.Cut("\n"+said, "\n"+mark+"\n")
	if started {
		said = after
	}
	if at := exit.FindStringSubmatchIndex(said); at != nil {
		if started && at[2] >= 0 {
			if code, err := strconv.Atoi(said[at[2]:at[3]]); err == nil {
				status = code
			}
		}
		said = said[:at[0]]
	}
	return said, status
}

// platform goes by the names of GitHub's machines, and by the labels that others have.
func platform(labels []string) string {
	on, arch := "", ""
	for _, l := range labels {
		l = strings.ToLower(l)
		switch {
		case strings.HasPrefix(l, "ubuntu-"):
			on, arch = "linux", cmp.Or(arch, "amd64")
		case strings.HasPrefix(l, "macos-"):
			on, arch = "darwin", cmp.Or(arch, "arm64")
		case l == "linux":
			on = "linux"
		case l == "macos":
			on = "darwin"
		}
		switch {
		case l == "arm64", strings.HasPrefix(l, "ubuntu-") && strings.Contains(l, "-arm"):
			arch = "arm64"
		case l == "x64", strings.HasPrefix(l, "macos-") && (strings.HasSuffix(l, "-large") || strings.HasSuffix(l, "-intel")):
			arch = "amd64"
		}
	}
	if on == "" || arch == "" {
		return ""
	}
	return on + "/" + arch
}

func between(from, to time.Time) float64 {
	if from.IsZero() || to.IsZero() {
		return 0
	}
	return max(0, to.Sub(from).Seconds())
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
