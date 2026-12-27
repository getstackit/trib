package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
)

// Reporting uses the watcher's local refs. A slow or unavailable forge must
// never delay landing or take the place of an approval.
func (t *Trib) reportToForge(parent context.Context, branch string, every time.Duration) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	repo := t.repo
	go func() {
		defer close(done)
		tick := time.NewTicker(max(5*time.Second, every))
		defer tick.Stop()
		since := time.Now().Truncate(time.Second)
		sent := map[string]adapter.StatusRequest{}
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if err := repo.sendProgress(ctx, branch, t.ForgeStatusURL, since, sent); err != nil && ctx.Err() == nil {
					fmt.Fprintf(t.out, "could not publish commit status: %v\n", err)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (r Repo) sendProgress(ctx context.Context, branch, url string, since time.Time, sent map[string]adapter.StatusRequest) error {
	head, err := r.newest(branch)
	if err != nil {
		return err
	}
	cfg, err := r.config(head)
	if err != nil || cfg.Adapters.Forge == "" {
		return err
	}
	q, err := r.queueProgress(branch, head)
	if err != nil {
		return err
	}
	landed, err := r.landings(head, "", mostPast)
	if err != nil {
		return err
	}
	updates := map[string]adapter.StatusRequest{}
	put := func(sha, state, description string) {
		description = strings.Join(strings.Fields(description), " ")
		if text := []rune(description); len(text) > 140 {
			description = string(text[:139]) + "…"
		}
		updates[sha] = adapter.StatusRequest{Version: adapter.Version, Ask: "status", Remote: remoteName, Target: branch, Commit: sha, State: state, Description: description, URL: url}
	}
	if p := q.report.Pulls; p != nil && p.Error == "" {
		for name, a := range p.Open {
			if !a.Submit || a.Into != branch || a.Head == "" || a.Head != q.unlanded.tips[name] {
				continue
			}
			pull, err := r.pull(p, name, a.Head)
			if err != nil {
				return err
			}
			if pull != nil && pull.ApprovalReason() != "" {
				put(a.Head, "pending", pull.ApprovalReason())
			}
		}
	}
	for i, req := range q.Requests {
		state, desc := progressText(q, req, i)
		put(req.SHA, state, desc)
	}
	for _, l := range landed {
		if !l.Time.Before(since) && updates[string(l.Request)].Commit == "" {
			put(string(l.Request), "success", "Landed on "+branch+" as "+short(l.Commit))
		}
	}
	for sha, prev := range sent {
		if _, ok := updates[sha]; !ok {
			if prev.State == "pending" {
				put(sha, "error", "No longer queued for this commit")
			} else {
				delete(sent, sha)
			}
		}
	}
	for sha, update := range updates {
		if sent[sha] == update {
			continue
		}
		var ans adapter.StatusAnswer
		if err := r.askAdapter(ctx, "trib-forge-"+cfg.Adapters.Forge, update, &ans); err != nil {
			return err
		}
		if !ans.Sent {
			return fmt.Errorf("forge did not accept status for %s", short(sha))
		}
		sent[sha] = update
	}
	return nil
}

func progressText(q *queueRead, req Request, i int) (string, string) {
	state, desc := "pending", req.State.Text()
	switch req.State {
	case QueueStateWaiting:
		desc = fmt.Sprintf("%s, %d ahead", desc, i)
	case QueueStateChecking:
		if w := q.Worker; w != nil && (req.id() == w.Request || q.report.Checking != nil && q.report.Checking.Request == w.Request && slices.Contains(q.report.With, req.id())) {
			var running, reused []string
			for _, c := range w.Checks {
				if c.State == CheckStateRunning {
					running = append(running, c.Name)
				}
				if c.Evidence != "" || c.Reused {
					reused = append(reused, c.Name)
				}
			}
			if len(running) > 0 {
				desc += ", running " + strings.Join(running, ", ")
			}
			if len(reused) > 0 {
				desc += ", reused " + strings.Join(reused, ", ")
			}
		}
	case QueueStateHeld:
		desc += ". " + req.Why
	case QueueStateReturned:
		state = "failure"
		desc = fmt.Sprintf("%s. Run trib explain -only %s. %s", desc, short(req.SHA), req.Why)
	}
	return state, desc
}
