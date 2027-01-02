package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/config"
)

// CleanCheck is what came of running a stage's checks from nothing on a commit that
// had already passed. It catches passes that were only thanks to files kept from
// earlier runs, on this machine or on one that supplied evidence. Checks get all files
// for it, so it also catches those that need more than they declare.
type CleanCheck struct {
	Commit string    `json:"commit"`
	Time   time.Time `json:"time"`
	Failed []string  `json:"failed,omitempty"` // until they pass from nothing on a newer commit
	Broke  []string  `json:"broke,omitempty"`  // what the search for the cause of that found
	// Culprits are the commits that broke those checks, for the checks where trib found one.
	Culprits map[string]string `json:"culprits,omitempty"`
	// Changed are the checks that now also fail on Passed, so no commit since then broke them.
	Changed []string `json:"changed,omitempty"`
	// Unsure are the checks that gave no answer. trib runs those again later on the same commit.
	// The ones that failed are in Failed too, as others need a fresh pass until then.
	Unsure []string `json:"unsure,omitempty"`
	Tries  int      `json:"tries,omitempty"` // how often trib tried for an answer on this commit
	// RanBy is the watcher that ran all the checks, if only the unsure ones are still missing.
	RanBy string `json:"ran_by,omitempty"`
	// Random says which checks gave different answers for the same files. Those aren't in Failed.
	Random []string `json:"random,omitempty"`
	Log    string   `json:"output,omitempty"` // the end of what those printed
	Passed string   `json:"passed,omitempty"` // the last commit on which none failed
	// VerifiedBy identifies the watcher that ran this entire clean check successfully.
	// A failed run can retain Passed and later lose its Failed list as checks recover.
	VerifiedBy string `json:"verified_by,omitempty"`
}

// Cleaning is how far a check from nothing has got. Its checks run one at a time.
type Cleaning struct {
	Commit  string    `json:"commit"`
	By      string    `json:"by,omitempty"` // the version of trib that runs it
	Started time.Time `json:"started"`
	Check   string    `json:"check"` // the one that runs now
	Done    int       `json:"done"`
	Of      int       `json:"of"`
}

func (c Cleaning) String() string {
	return fmt.Sprintf("checking %s again from nothing for %s, %d of %d checks done, now %s",
		short(c.Commit), time.Since(c.Started).Round(time.Second), c.Done, c.Of, c.Check)
}

// checkClean starts a clean check of a stage's newest verified commit in the
// background, if there hasn't been one for a while and there is something new to
// check. The tag stays where it is whatever the answer, but a check that fails has to
// run from nothing after that, whether or not a commit brings evidence for it.
func (t *Trib) checkClean(ctx context.Context, p *plan) {
	if t.clean && !slices.ContainsFunc(p.checks, func(c plannedCheck) bool { return len(c.Files) > 0 }) {
		return // that is all it does anyway
	}
	if t.schedule.interval <= 0 || p.target == "" || p.pending > 0 || p.stage.Environment != "" {
		return
	}
	last := t.live.lastClean()
	ctx, finish, ok := t.schedule.start(ctx, time.Now(), last, p.target)
	if !ok {
		return
	}
	fmt.Fprintf(t.out, "%s: checking %s again from nothing\n", p.stage.Name, short(p.target))
	backend := apart(t.backend)
	side := t.independentChecks(backend)
	t.searches.wg.Go(func() {
		defer finish()
		defer t.live.cleaning(nil)
		began := time.Now()
		result, checks := CleanCheck{Commit: p.target, Passed: last.Passed}, p.checks
		retry := last.Commit == p.target
		if retry {
			result, checks = last.without(last.Unsure), nil
			for _, c := range p.checks {
				if slices.Contains(last.Unsure, c.name) {
					checks = append(checks, c)
				}
			}
		}
		result.Tries++
		wait := result.retryAfter(t.schedule.interval)
		lacking := map[string]string{} // checks that need files they don't declare, with what they ask
		var wrong []Disproof
		timing := Timing{Commit: p.target, By: "clean"}
		// One at a time, to leave room for whatever arrives in the meantime.
		for i, c := range checks {
			t.live.cleaning(&Cleaning{Commit: p.target, By: t.version, Started: began, Check: c.name, Done: i, Of: len(checks)})
			job := c.jobFor(p.target)
			job.Aside, job.Muted = true, t.mutedOf(c)
			var output bytes.Buffer
			var res Result
			var err error
			if job.Command, err = t.commandWith(ctx, c, p.target); err == nil {
				res, err = t.runForgiving(ctx, backend, c, job, &output)
			}
			if untold(err) != nil {
				result.Unsure = append(result.Unsure, c.name)
				fmt.Fprintf(t.out, "  %v\n", err)
				continue
			}
			var n tries
			var past checkHistory
			silent := false // a later run had no answer
			if err == nil {
				n.add(res.Passed(), res.Tests)
			}
			for err == nil && n.again(res) {
				t.saw(c, p.target, res, past.failed[c.key], true)
				was := c
				was.tests = res.Tests
				past.recordFailure(was, failureOf(res.Tests, output.String()))
				var more bytes.Buffer
				next, problem := t.runForgiving(ctx, backend, c, job, &more)
				if silent = untold(problem) != nil; silent {
					break // what failed before still counts
				}
				if res, err, output = next, problem, more; err == nil {
					n.add(res.Passed(), res.Tests)
				}
			}
			before := past.failed[c.key]
			if err == nil && n.failed > 0 && res.Passed() && len(res.Muted) == 0 {
				flake := t.flake(c, p.target, before)
				flake.By = "clean"
				t.live.flaked(flake)
				said := fmt.Sprintf("%s fails at random: it %s in a fresh checkout", withNames(c.name, before.tests, len(before.tests)), &n)
				result.Random = append(result.Random, said)
			}
			var answer, culprit string
			var changed bool
			if err == nil && !res.Passed() {
				why := ""
				if silent {
					why = "The next one couldn't tell"
				} else if res.Late == 0 && t.uncertain(c, &n) {
					why = "Every failing test also passed on these files"
				} else {
					var lacks bool
					if lacks, changed, answer, culprit, err = side.explain(ctx, c, last.Passed, p.target); lacks {
						lacking[c.name] = c.Asks()
					}
					if untold(err) != nil {
						why, err = "Looking for the cause got no answer", nil
					}
				}
				if why != "" {
					answer = fmt.Sprintf("inconclusive after %s. %s. A fresh pass is required, and trib tries again after %s", plural(n.runs, "run"), why, inWords(wait))
					result.Unsure = append(result.Unsure, c.name)
				}
			}
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				fmt.Fprintf(t.out, "couldn't check %s from nothing: %s: %v\n", short(p.target), c.name, err)
				return
			}
			t.saw(c, p.target, res, before, true)
			state := CheckStatePassed
			if res.Passed() && len(res.Muted) == 0 && t.doubts(c) {
				t.live.trust(c)
			}
			if !res.Passed() {
				state = "failed"
				result.Failed = append(result.Failed, c.name)
				wrong = append(wrong, Disproof{Check: c.name, Key: c.key, Commit: p.target, Time: time.Now()})
				if culprit != "" {
					if result.Culprits == nil {
						result.Culprits = map[string]string{}
					}
					result.Culprits[c.name] = culprit
				}
				if changed {
					result.Changed = append(result.Changed, c.name)
				}
				if answer != "" {
					result.Broke = append(result.Broke, c.name+": "+answer)
				}
				result.Log += fmt.Sprintf("%s:\n%s\n", c.name, failureOf(res.Tests, output.String()))
			}
			timing.Checks = append(timing.Checks, CheckTime{c.name, state, res.Run.Seconds(), res.Memory})
		}
		result.Time, timing.Time = time.Now(), time.Now()
		result.Log = tail(result.Log)
		whole := isID(t.version) && (!retry || last.RanBy == t.version)
		switch {
		case len(result.Failed) == 0 && len(result.Unsure) == 0:
			result.Passed, result.RanBy = p.target, ""
			if len(timing.Checks) > 0 && whole {
				result.VerifiedBy = t.version
			}
		case whole && !slices.ContainsFunc(result.Failed, func(name string) bool { return !slices.Contains(result.Unsure, name) }):
			result.RanBy = t.version
		default:
			result.RanBy = ""
		}
		if retry {
			timing.Checks = nil // others compare whole runs
		}
		t.live.cleaned(result, timing, lacking, wrong)
		fmt.Fprintf(t.out, "%s\n", result)
		for _, line := range result.Broke {
			fmt.Fprintf(t.out, "  %s\n", line)
		}
		for name := range lacking {
			fmt.Fprintf(t.out, "  %s\n", ShortCheckWarning(name))
		}
		fmt.Fprint(t.out, result.Log)
	})
}

func (t *Trib) giveWay() {
	if t.schedule.yield(time.Now()) {
		fmt.Fprintln(t.out, "the check from nothing has to wait for this")
	}
}

// explain looks into a check that fails from nothing with all files, on a commit that
// had passed it. It says whether that is because the check declares less than it needs,
// and what broke it since a commit on which it did pass, if there is one. If the same check
// fails there now too, no commit did, and it has changed.
func (t *Trib) explain(ctx context.Context, c plannedCheck, passed, target string) (lacks, changed bool, answer, culprit string, err error) {
	if len(c.Files) > 0 && !c.all {
		job, err := t.job(ctx, c, target)
		if err != nil {
			return false, false, "", "", err
		}
		job.Aside = true
		res, err := t.runForgiving(ctx, t.backend, c, job, io.Discard)
		if err != nil {
			return false, false, "", "", err
		}
		lacks = job.Files != nil && res.Passed()
	}
	if passed == "" {
		return lacks, false, "", "", nil
	}
	if on, err := t.repo.contains(target, passed); err != nil || !on {
		return lacks, false, "", "", err
	}
	out, err := t.repo.git("rev-list", "--first-parent", "--reverse", passed+".."+target)
	if err != nil || out == "" {
		return lacks, false, "", "", err
	}
	c.all = true
	answer, culprit, settled, err := t.blameOne(ctx, strings.Fields(out), c, nil, 2, nil)
	if err != nil || !settled || culprit != "" {
		return lacks, false, answer, culprit, err
	}
	// A new check or command never passed there, so that it fails there says nothing.
	config, err := t.repo.config(passed)
	if err != nil {
		return lacks, false, answer, "", err
	}
	if was, ok := config.Checks[c.name]; ok && was.Asks() == c.Asks() {
		return lacks, true, fmt.Sprintf("now fails on %s too, which passed before, so no commit since then broke it", short(passed)), "", nil
	}
	return lacks, false, answer, "", nil
}

// ShortCheckWarning explains why a check now sees every file.
func ShortCheckWarning(check string) string {
	return check + " needs files that it doesn't declare, so it gets all of them until its files or what to ignore in " + config.File + " change"
}

// without returns what is left without some checks.
func (c CleanCheck) without(names []string) CleanCheck {
	gone := func(name string) bool { return slices.Contains(names, name) }
	c.Failed = slices.DeleteFunc(slices.Clone(c.Failed), gone)
	c.Changed = slices.DeleteFunc(slices.Clone(c.Changed), gone)
	c.Unsure = slices.DeleteFunc(slices.Clone(c.Unsure), gone)
	c.Broke = slices.DeleteFunc(slices.Clone(c.Broke), func(said string) bool { name, _, _ := strings.Cut(said, ": "); return gone(name) })
	c.Culprits = maps.Clone(c.Culprits)
	for _, name := range names {
		delete(c.Culprits, name)
	}
	if len(c.Failed) == 0 {
		c.Log, c.Broke = "", nil
	}
	return c
}

// retryAfter is how long trib waits before it runs the unsure checks again, which gets longer.
func (c CleanCheck) retryAfter(interval time.Duration) time.Duration {
	return interval << min(max(0, c.Tries-1), 4)
}

func (c CleanCheck) String() string {
	if len(c.Failed) > 0 {
		return fmt.Sprintf("%s passed on %s, but failed when run again in a fresh checkout with all files", strings.Join(c.Failed, ", "), short(c.Commit))
	}
	if len(c.Random) > 0 {
		return fmt.Sprintf("%s was checked from nothing. %s", short(c.Commit), strings.Join(c.Random, ". "))
	}
	if len(c.Unsure) > 0 {
		return fmt.Sprintf("%s was checked from nothing, but %s couldn't tell. trib tries again", short(c.Commit), strings.Join(c.Unsure, ", "))
	}
	return fmt.Sprintf("%s also passed from nothing", short(c.Commit))
}

func (r *reporter) lastClean() CleanCheck {
	if r == nil {
		return CleanCheck{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.report.Clean == nil {
		return CleanCheck{}
	}
	return *r.report.Clean
}

// cleaning says how far a check from nothing has got, or with nil that it is over.
func (r *reporter) cleaning(c *Cleaning) {
	if r == nil {
		return
	}
	r.mu.Lock()
	same := c == nil && r.report.Cleaning == nil
	r.mu.Unlock()
	if !same {
		r.update(func(rep *Report) { rep.Cleaning = c })
	}
}

func (r *reporter) cleaned(c CleanCheck, timing Timing, short map[string]string, wrong []Disproof) {
	r.update(func(rep *Report) {
		rep.Clean, rep.Cleaning = &c, nil
		rep.Disproved = disproving(rep.Disproved, wrong)
		all := maps.Clone(rep.Short) // the old one may be on its way out
		if all == nil {
			all = map[string]string{}
		}
		maps.Copy(all, short)
		rep.Short = all
		if len(timing.Checks) > 0 {
			rep.Timings = newest(append([]Timing{timing}, rep.Timings...))
		}
	})
}

// distrusts says whether a check failed when it last ran from nothing, though it had
// passed.
func (r *reporter) distrusts(check string) bool {
	return slices.Contains(r.lastClean().Failed, check)
}

// trust takes that back, now that the check has passed from nothing. What was disproved on
// other files stays that way.
func (r *reporter) trust(check plannedCheck) {
	r.update(func(rep *Report) {
		rep.Disproved = slices.DeleteFunc(slices.Clone(rep.Disproved), func(d Disproof) bool { return d.Key == check.key })
		if rep.Clean == nil {
			return
		}
		c := rep.Clean.without([]string{check.name})
		rep.Clean = &c
	})
}

// short says whether a check turned out to need files that it doesn't declare, and
// still declares the same.
func (r *reporter) short(name string, c Check) bool {
	if r == nil || len(c.Files) == 0 {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.report.Short[name] == c.Asks()
}
