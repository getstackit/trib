package engine

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// LandedPull is a pull request that work came from, as trib knew it when it landed that.
type LandedPull struct {
	Number int    `json:"number"`
	URL    string `json:"url,omitempty"`
	By     string `json:"by,omitempty"` // who opened it, if the forge says so
	// Approved has who approved what landed. Nobody did for a part of a stack that was approved
	// as a whole.
	Approved []string `json:"approved,omitempty"`
}

// landedPulls returns the open pull requests whose commits are in some work, by number. The work
// can bring several if it is a stack.
func (r Repo) landedPulls(p *Pulls, work []workCommit) ([]LandedPull, error) {
	if p == nil {
		return nil, nil
	}
	var found []LandedPull
	for _, branch := range slices.Sorted(maps.Keys(p.Open)) {
		tip := p.Seen[branch].Commit
		if !slices.ContainsFunc(work, func(c workCommit) bool { return c.sha == tip }) {
			continue
		}
		pull, err := r.pull(p, branch, tip)
		if err != nil {
			return nil, err
		}
		l := LandedPull{Number: pull.Number, URL: pull.URL, By: p.Open[branch].Author}
		if pull.State == "approved" {
			l.Approved = pull.By
		}
		found = append(found, l)
	}
	slices.SortFunc(found, func(a, b LandedPull) int { return a.Number - b.Number })
	return found, nil
}

// Who reviewed work that landed, for PastLanding.
const (
	reviewedByOthers = "reviewed"
	reviewedByAuthor = "own" // whoever opened the pull request approved it, and nobody else did
	notReviewed      = "none"
)

// reviewOf says that of all that a landing brought. A stack is only reviewed if somebody else
// approved each part that has an approval of its own.
func reviewOf(pulls []LandedPull) string {
	review := notReviewed
	for _, l := range pulls {
		switch {
		case len(l.Approved) == 0:
		case len(l.Approved) == 1 && l.Approved[0] == l.By:
			return reviewedByAuthor
		default:
			review = reviewedByOthers
		}
	}
	return review
}

// trailer says that on one line. The names and the address come from the forge, so they are
// escaped to keep them from saying anything else.
func (l LandedPull) trailer() string {
	s := fmt.Sprintf("%s: %d", pullTrailer, l.Number)
	add := func(key string, values ...string) {
		var escaped []string
		for _, v := range values {
			escaped = append(escaped, url.QueryEscape(v))
		}
		if all := strings.Join(escaped, ","); all != "" {
			s += " " + key + "=" + all
		}
	}
	add("by", l.By)
	add("approved", l.Approved...)
	if u, err := url.Parse(l.URL); err == nil && (u.Scheme == "https" || u.Scheme == "http") {
		s += " url=" + u.String()
	}
	return s
}

// readLandedPulls reads the values of such trailers.
func readLandedPulls(values []string) (pulls []LandedPull) {
	for _, value := range values {
		number, rest, _ := strings.Cut(value, " ")
		n, err := strconv.Atoi(number)
		if err != nil {
			continue
		}
		l := LandedPull{Number: n}
		for field := range strings.FieldsSeq(rest) {
			key, value, _ := strings.Cut(field, "=")
			switch key {
			case "by":
				l.By, _ = url.QueryUnescape(value)
			case "approved":
				for name := range strings.SplitSeq(value, ",") {
					if name, err := url.QueryUnescape(name); err == nil && name != "" {
						l.Approved = append(l.Approved, name)
					}
				}
			case "url":
				l.URL = value
			}
		}
		pulls = append(pulls, l)
	}
	return pulls
}

func (l LandedPull) String() string {
	s := fmt.Sprintf("pull request #%d", l.Number)
	if len(l.Approved) > 0 {
		s += " approved by " + strings.Join(l.Approved, " and ")
	}
	return s
}

// PullsText names them all, or is empty if there are none.
func PullsText(pulls []LandedPull) string {
	var all []string
	for _, l := range pulls {
		all = append(all, l.String())
	}
	return strings.Join(all, ", ")
}
