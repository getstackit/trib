package engine

import (
	"context"
	"slices"
	"strings"
	"time"
)

// RetryReport separates measurements from the local log, queue events and
// commit evidence. A successful trailer alone says nothing about retries
// that never succeeded.
type RetryReport struct {
	Since       time.Time      `json:"since"`
	Local       []LocalRetries `json:"local"`
	Commit      []RetryRate    `json:"commit"`
	Landing     []RetryRate    `json:"landing"`
	BaseSeconds float64        `json:"base_seconds"`
	Recovered   map[int]int    `json:"recovered_after_failures"`
	Groups      []FailureGroup `json:"groups"`
	Returned    int            `json:"returned"`
	Unchanged   []string       `json:"landed_unchanged"`
	After       []FailureGroup `json:"after_landing"`
}

type RetryRate struct {
	Attempt   int     `json:"attempt"`
	Tried     int     `json:"tried"`
	Recovered int     `json:"recovered"`
	Seconds   float64 `json:"seconds"`
}

type FailureGroup struct {
	Time   time.Time `json:"time"`
	Commit string    `json:"commit"`
	Source string    `json:"source"`
	Checks []string  `json:"checks"`
	Hint   string    `json:"hint,omitempty"`
}

func (t *Reader) Retries(ctx context.Context, branch string) (RetryReport, error) {
	head, _, err := t.sync(ctx, branch)
	if err != nil {
		return RetryReport{}, err
	}
	past, err := t.repo.past(head)
	if err != nil {
		return RetryReport{}, err
	}
	events, err := t.repo.assemblyEvents(branch)
	if err != nil {
		return RetryReport{}, err
	}
	since := time.Now().Add(-bookTime)
	local, err := t.repo.localRetries(branch, since)
	if err != nil {
		return RetryReport{}, err
	}
	return retryReport(since, local, past, events), nil
}

func addRetry(rates *[]RetryRate, attempt int, passed bool, seconds float64) {
	if attempt < 2 {
		return
	}
	for len(*rates) < attempt-1 {
		*rates = append(*rates, RetryRate{Attempt: len(*rates) + 2})
	}
	rate := &(*rates)[attempt-2]
	rate.Tried++
	if passed {
		rate.Recovered++
	}
	rate.Seconds = milli(rate.Seconds + seconds)
}

func retryReport(since time.Time, local []LocalRetries, past []*pastCommit, events []Event) RetryReport {
	r := RetryReport{Since: since, Local: local, Recovered: map[int]int{}}
	groups := map[string]*FailureGroup{}
	group := func(id, source, commit string, at time.Time, check string) *FailureGroup {
		g := groups[id]
		if g == nil {
			g = &FailureGroup{Time: at, Commit: commit, Source: source}
			groups[id] = g
		}
		if !slices.Contains(g.Checks, check) {
			g.Checks = append(g.Checks, check)
		}
		return g
	}
	for _, h := range local {
		n := 0
		for _, a := range h.Attempts {
			if a.Base {
				r.BaseSeconds = milli(r.BaseSeconds + a.Seconds)
				continue
			}
			n++
			addRetry(&r.Commit, n, a.Passed, a.Seconds)
			if n == 1 && !a.Passed {
				g := group("local "+h.Time.String()+h.Candidate, "local", h.Candidate, h.Time, h.Check)
				if hint := failureHint(a.Output); hint != "" {
					g.Hint = hint
				}
			}
		}
	}
	// Only a matching landing trailer can tie a handback to the exact tip.
	// A different base or a repaired environment can still explain a recovery.
	landed := map[string]*pastCommit{}
	recovered := map[EvidenceKey]bool{}
	for _, p := range past {
		if p.when.Before(since) {
			continue
		}
		if len(said(p.message, landedTrailer)) > 0 {
			landed[p.sha] = p
		}
		for _, e := range p.proofs {
			if e.failed > 0 && len(e.muted) == 0 {
				group("proof "+p.sha, "evidence", p.sha, p.when, e.check)
				if !recovered[e.key] {
					recovered[e.key] = true
					r.Recovered[e.failed]++
				}
			}
		}
	}
	returned := map[string]time.Time{}
	runs := map[[4]string]int{}
	for _, e := range events {
		if e.Time.Before(since) {
			continue
		}
		if e.Run != "" && e.Kind.ranCheck() {
			id := [4]string{e.Run, e.Commit, e.Stage, e.Check}
			// A second pass can be a reused result in a continued batch.
			// Only count actual runs following a failure on this tip.
			if runs[id] > 0 && e.Seconds > 0 {
				addRetry(&r.Landing, runs[id]+1, e.Kind == CheckPassed && len(e.Muted) == 0, e.Seconds)
			}
			if e.Kind == CheckFailed {
				runs[id]++
				group("run "+e.Run, "landing", e.Commit, e.Time, e.Check)
			} else {
				delete(runs, id)
			}
		}
		switch e.Kind {
		case WorkReturned:
			if e.Commit != "" && len(e.Checks) > 0 {
				returned[e.Commit] = e.Time
			}
		case CheckFailed, EvidenceDisproved:
			if e.Run != "" || landed[e.Commit] == nil {
				continue
			}
			g := group("after "+e.Commit, "after landing", e.Commit, e.Time, e.Check)
			if slices.ContainsFunc(landed[e.Commit].proofs, func(p evidence) bool { return p.check == e.Check && p.failed > 0 && len(p.muted) == 0 }) {
				g.Hint = "a check that recovered failed again"
			}
		}
	}
	r.Returned = len(returned)
	for _, p := range landed {
		var l Landing
		l.read(said(p.message, landedTrailer)[0])
		tip := string(l.Request)
		if when, ok := returned[tip]; ok && !p.when.Add(time.Second).Before(when) {
			r.Unchanged = append(r.Unchanged, tip)
			delete(returned, tip)
		}
	}
	slices.Sort(r.Unchanged)
	for _, g := range groups {
		slices.Sort(g.Checks)
		if g.Source == "after landing" {
			r.After = append(r.After, *g)
			continue
		}
		if len(g.Checks) < 2 {
			continue
		}
		if g.Hint == "" && (slices.Contains(g.Checks, "format") || slices.Contains(g.Checks, "static-analysis")) {
			g.Hint = "check shared setup, tools and machine availability"
		}
		r.Groups = append(r.Groups, *g)
	}
	newestFirst := func(a, b FailureGroup) int {
		if c := b.Time.Compare(a.Time); c != 0 {
			return c
		}
		return strings.Compare(a.Commit+a.Source, b.Commit+b.Source)
	}
	slices.SortFunc(r.Groups, newestFirst)
	slices.SortFunc(r.After, newestFirst)
	return r
}

// These are leads from command output, never used for trust or attribution.
func failureHint(output string) string {
	s := strings.ToLower(output)
	switch {
	case strings.Contains(s, "no space left on device"):
		return "check free space and inodes"
	case strings.Contains(s, "cannot lock ref"), strings.Contains(s, "index.lock"):
		return "check Git locks and concurrent checkouts"
	case strings.Contains(s, "out of memory"), strings.Contains(s, "cannot allocate memory"):
		return "check memory pressure"
	case strings.Contains(s, "no such host"), strings.Contains(s, "temporary failure in name resolution"):
		return "check DNS and network availability"
	}
	return ""
}
