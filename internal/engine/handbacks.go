package engine

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"
)

// HandBacks says how often work came back, and why.
type HandBacks struct {
	Returned int        `json:"returned"`
	Landed   int        `json:"landed"`  // in the same time
	Reasons  []HandBack `json:"reasons"` // the most frequent first
}

// HandBack is all work that came back for one reason. The counts of its files or checks can
// add up to more than Count, as work can conflict in several files.
type HandBack struct {
	Reason Reason  `json:"reason"`
	Count  int     `json:"count"`
	Files  []Tally `json:"files,omitempty"`  // that it conflicted in
	Checks []Tally `json:"checks,omitempty"` // that failed
}

// Tally is how often something was named.
type Tally struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// handBacks counts what came back since then. It is nil if nothing did.
func handBacks(events []Event, from time.Time) *HandBacks {
	type tallies struct {
		count         int
		files, checks map[string]int
	}
	type answer struct {
		landing string
		reason  Reason
	}
	h := &HandBacks{}
	reasons, seen := map[Reason]*tallies{}, map[answer]bool{}
	for _, e := range events {
		if e.Time.Before(from) {
			continue
		}
		if e.Kind == WorkLanded {
			h.Landed++
		}
		if e.Kind != WorkReturned {
			continue
		}
		// Work that waits for a review comes back again when only the wording changes.
		if key := (answer{e.Landing, e.Reason}); e.Landing != "" {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		h.Returned++
		r := reasons[e.Reason]
		if r == nil {
			r = &tallies{files: map[string]int{}, checks: map[string]int{}}
			reasons[e.Reason] = r
		}
		r.count++
		for _, file := range conflictFiles(e) {
			r.files[file]++
		}
		for _, check := range e.Checks {
			r.checks[check]++
		}
	}
	if h.Returned == 0 {
		return nil
	}
	for reason, r := range reasons {
		h.Reasons = append(h.Reasons, HandBack{reason, r.count, ranked(r.files), ranked(r.checks)})
	}
	slices.SortFunc(h.Reasons, func(a, b HandBack) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Reason, b.Reason))
	})
	return h
}

func ranked(counts map[string]int) []Tally {
	var all []Tally
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		all = append(all, Tally{name, counts[name]})
	}
	slices.SortStableFunc(all, func(a, b Tally) int { return cmp.Compare(b.Count, a.Count) })
	return all
}

// conflictFiles returns the files that work came back for. Events from before they had Files
// only name them in Why: "conflicts with main at 0b49d760 in a.js, b.js. It was built on ...".
func conflictFiles(e Event) []string {
	if len(e.Files) > 0 || e.Reason != ReasonConflict {
		return e.Files
	}
	where, files, ok := strings.Cut(e.Why, " in ")
	if !ok || !strings.HasPrefix(where, "conflicts with ") {
		return nil
	}
	files, _, _ = strings.Cut(files, ". ")
	return strings.Split(files, ", ")
}
