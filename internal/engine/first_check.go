package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/getstackit/trib/internal/config"
)

// FirstCheck tries the first stage in clean checkouts of a temporary commit.
// Only the worker pool is shared with Watch. No evidence is read or published.
func (t *Trib) FirstCheck(ctx context.Context, data string, say func(string)) error {
	pool, ok := t.backend.(*Pool)
	if !ok {
		return errors.New("this project has no worker pool")
	}
	cfg, err := config.Parse([]byte(data))
	if err != nil {
		return err
	}
	stage := cfg.Stages[0]
	for _, name := range stage.Checks {
		check := cfg.Checks[name]
		if check.RunsOn != "" || len(check.Secrets) != 0 {
			return fmt.Errorf("%s needs a named worker or secrets. Try checks without those first", name)
		}
	}
	r := pool.repo
	if err := r.fetch(ctx, "main"); err != nil {
		return err
	}
	base, err := r.commit(remoteBranchRef("main"))
	if err != nil {
		return err
	}
	blob, err := r.commands().Input(ctx, data, "hash-object", "-w", "--stdin")
	if err != nil {
		return err
	}
	tree, err := r.replaceFiles(ctx, base, "100644 "+blob+"\t"+config.File+"\x00")
	if err != nil {
		return err
	}
	commit, err := r.commitTree(ctx, "trib: try proposed checks\n", tree, base)
	if err != nil {
		return err
	}
	trial := newTrib(r, pool, t.out)
	say(fmt.Sprintf("Trying %s on main at %s", stage.Name, short(base)))
	for _, name := range stage.Checks {
		c := plannedCheck{name: name, kind: stage.Name, Check: cfg.Used(stage, name)}
		job, err := trial.job(ctx, c, commit)
		if err != nil {
			return err
		}
		job.Once = true
		pool.mu.Lock()
		available := pool.served(job.scheduled())
		pool.mu.Unlock()
		if !available {
			return fmt.Errorf("no connected worker takes %s. Check the worker logs and retry", stage.Name)
		}
		say("Running " + name)
		var out bytes.Buffer
		res, err := pool.Run(ctx, job.scheduled(), &out)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if out.Len() > 0 {
			say(tail(out.String()))
		}
		if res.Late > 0 {
			return fmt.Errorf("%s exceeded its limit of %s", name, job.Limit)
		}
		if !res.Passed() {
			return fmt.Errorf("%s failed on %s", name, res.worker)
		}
		line := fmt.Sprintf("%s passed on %s in %s", name, res.worker, round(res.Run))
		if res.Memory > 0 {
			line += ", peak app memory " + res.Memory.String()
		}
		say(line)
	}
	return nil
}
