package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
)

const (
	// reportsAtLeast is how often trib looks at what it told the forge although nothing changed
	// here, since some of it goes by the time.
	reportsAtLeast = time.Minute
	// reportsAgain is how long trib waits after the forge refused something, which doubles up to
	// mostReportsAgain. A login that may not do it can't until a person changes that.
	reportsAgain, mostReportsAgain = 10 * time.Second, 10 * time.Minute
	// landedBefore is for what landed while nothing was running to say so.
	landedBefore = 30 * time.Minute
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
		since := time.Now().Add(-landedBefore)
		sent := map[string]adapter.StatusRequest{}
		side := newTrib(t.repo, t.backend, t.out) // the watcher uses its own at the same time
		known := map[string]attested{}
		var next time.Time
		var refs, problem string
		wait := reportsAgain
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			now, err := repo.git("for-each-ref", "--format=%(objectname) %(refname)")
			if err == nil && (problem != "" || now == refs) && time.Now().Before(next) {
				continue
			}
			if err == nil {
				err = repo.sendProgress(ctx, branch, t.ForgeStatusURL, since, sent, func(sha string) attested {
					a, ok := known[sha]
					if !ok {
						// Without a trib.yaml that can be read there is nothing to say.
						a, _ = side.attests(sha, branch)
						known[sha] = a
					}
					return a
				})
			}
			if ctx.Err() != nil {
				return
			}
			refs, next = now, time.Now().Add(reportsAtLeast)
			if err == nil {
				problem, wait = "", reportsAgain
				continue
			}
			if problem != err.Error() {
				problem = err.Error()
				fmt.Fprintf(t.out, "could not say on the forge how work is doing: %v\n", err)
			}
			next, wait = time.Now().Add(wait), min(2*wait, mostReportsAgain)
		}
	}()
	return func() { cancel(); <-done }
}

// standing is what the forge shows about some work.
type standing struct {
	state, place  string
	text, details string
}

func (r Repo) sendProgress(ctx context.Context, branch, url string, since time.Time, sent map[string]adapter.StatusRequest, attests func(sha string) attested) error {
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
	put := func(sha string, p standing, pull *Pull) {
		switch p.place {
		case adapter.PlaceApproval, adapter.PlaceLine, adapter.PlaceOutside:
			if p.state != "pending" {
				break
			}
			a := attests(sha)
			if p.place == adapter.PlaceApproval && a.passed > 0 {
				p.text += ". " + a.String()
			}
			p.details = strings.TrimSpace(p.details + "\n\n" + a.details())
		}
		text := strings.Join(strings.Fields(p.text), " ")
		if all := []rune(text); len(all) > 140 {
			if !strings.Contains(p.details, p.text) {
				p.details = strings.TrimSpace(text + "\n\n" + p.details)
			}
			text = string(all[:139]) + "…"
		}
		update := adapter.StatusRequest{Version: adapter.Version, Ask: "status", Remote: remoteName, Target: branch, Commit: sha,
			State: p.state, Place: p.place, Description: text, Details: p.details, URL: url}
		if pull != nil {
			update.Number = pull.Number
			if pull.State == "approved" {
				update.ApprovedBy = strings.Join(pull.By, ", ")
			}
		} else if open, ok := updates[sha]; ok {
			// A new request can appear before the watcher attaches its pull request.
			update.Number, update.ApprovedBy = open.Number, open.ApprovedBy
		}
		updates[sha] = update
	}
	open := map[string]bool{}
	if p := q.report.Pulls; p != nil && p.Error == "" {
		for _, name := range slices.Sorted(maps.Keys(p.Open)) {
			a := p.Open[name]
			if a.Head == "" || a.Head != q.unlanded.tips[name] {
				continue
			}
			pull, err := r.pull(p, name, a.Head)
			if err != nil {
				return err
			}
			said, err := r.outside(q, name, a.Head, branch, head, pull)
			if err != nil {
				return err
			}
			put(a.Head, said, pull)
			open[a.Head] = true
		}
	}
	// What has no pull request has nobody who looks at it there.
	ahead := 0
	for _, req := range q.Requests {
		if _, told := sent[req.SHA]; told || open[req.SHA] || req.Pull != nil {
			put(req.SHA, standingOf(q, req, ahead), req.Pull)
		}
		if req.State == QueueStateWaiting || req.State == QueueStateChecking {
			ahead++
		}
	}
	for _, l := range landed {
		sha := string(l.Request)
		if _, told := sent[sha]; !l.Time.Before(since) && updates[sha].Commit == "" && (told || l.pull) {
			number := l.pullNumber
			if told && sent[sha].Number != 0 {
				number = sent[sha].Number
			}
			put(sha, standing{"success", adapter.PlaceLanded, "Landed on " + branch + " as " + short(l.Commit), ""}, &Pull{Number: number})
		}
	}
	for sha, prev := range sent {
		if _, ok := updates[sha]; !ok {
			if prev.State == "pending" {
				put(sha, standing{"error", adapter.PlaceOutside, "No longer queued for this commit", ""}, nil)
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
			return fmt.Errorf("the forge did not accept a status for %s", short(sha))
		}
		sent[sha] = update
	}
	return nil
}

// outside says how a pull request is doing that isn't in the queue.
func (r Repo) outside(q *queueRead, name, sha, target, head string, pull *Pull) (standing, error) {
	if pull.State != "approved" {
		return standing{"pending", adapter.PlaceApproval, pull.missing(), ""}, nil
	}
	next, err := r.toQueue(q, Branch{Name: name, SHA: sha, Pull: pull}, target, head)
	return standing{"pending", adapter.PlaceOutside, next, ""}, err
}

// missing is ApprovalReason for whoever looks at the pull request already.
func (p *Pull) missing() string {
	who := strings.Join(p.By, " and ")
	switch p.State {
	case "draft":
		return "Waits until this isn't a draft any more"
	case "refused":
		return who + " asked for changes"
	case "changed":
		return "Changed since " + who + " approved it, so it waits for another approval"
	}
	return "Waits for an approval"
}

// standingOf says how work in the queue is doing, with how many others there are before it.
func standingOf(q *queueRead, req Request, ahead int) standing {
	switch req.State {
	case QueueStateWaiting:
		p := standing{"pending", adapter.PlaceLine, "Next in line", ""}
		if ahead > 0 {
			p.text = "In line behind " + plural(ahead, "other")
		}
		if q.Stopped != nil {
			p.text += ", and " + q.Stopped.String()
		} else if by := q.Pause.LandingText(); by != "" {
			p.text += ", and " + by
		}
		return p
	case QueueStateChecking:
		text, details := checksOf(q, req)
		return standing{"pending", adapter.PlaceChecks, text, details}
	case QueueStateReturned:
		return standing{"failure", adapter.PlaceBack, "Handed back: " + req.Why, strings.TrimSpace(req.Why + "\n" + req.Next)}
	case QueueStateHeld:
	}
	if req.Pull != nil && req.Reason == ReasonNeedsApproval && !slices.Contains([]string{"approved", ""}, req.Pull.State) && !req.Pull.over() {
		return standing{"pending", adapter.PlaceApproval, req.Pull.missing(), ""}
	}
	return standing{"pending", adapter.PlaceLine, "Held: " + req.Why, strings.TrimSpace(req.Why + "\n" + req.Next)}
}

// checksOf says how far the checks of some work are, if they are the ones the watcher tells about.
func checksOf(q *queueRead, req Request) (text, details string) {
	w := q.Worker
	if w == nil || len(w.Checks) == 0 || req.id() != w.Request && (!q.report.checking(req.id()) || q.report.Checking.Request != w.Request) {
		return "Its checks are running", ""
	}
	passed, failed := 0, 0
	var lines []string
	for _, c := range w.Checks {
		said := string(c.State)
		switch {
		case c.State == CheckStateFailed:
			failed++
		case c.Evidence != "" || c.Reused:
			passed++
			said = "passed before"
		case c.State == CheckStatePassed:
			passed++
		}
		lines = append(lines, c.Name+": "+said)
	}
	text = fmt.Sprintf("%d of %d checks passed", passed, len(w.Checks))
	if failed > 0 {
		text += fmt.Sprintf(", %d failed", failed)
	}
	return text, strings.Join(lines, "\n")
}
