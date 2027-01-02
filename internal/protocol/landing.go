package protocol

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// LandedTrailer is the commit trailer that records a landing.
const LandedTrailer = "Trib-Landed"

// Landing is the value of a Trib-Landed trailer. A recorded wait can stand alone.
type Landing struct {
	Scope    string
	Branch   string
	Request  string
	Waited   time.Duration
	Timed    bool
	Together int
	Phases   *LandingPhases
	Run      string
	ID       string
	Pulls    *int // nil when the watcher did not record a count
	Proof    *LandingProof
}

// LandingPhases partitions elapsed wall time through creation of the merge.
type LandingPhases struct {
	Approval, Queue, Verification, Merge time.Duration
	// Retries is the part of Queue spent on checks that failed. Older watchers left it out.
	Retries time.Duration
}

// LandingProof identifies the watcher build and how many fresh checks it ran.
type LandingProof struct {
	Build   string
	Checked int
}

// Trailer formats a complete trailer line.
func (l Landing) Trailer() string {
	var line strings.Builder
	fmt.Fprintf(&line, "%s: %s request=%s waited=%s together=%d", LandedTrailer, l.Branch, l.Request, l.Waited, l.Together)
	if p := l.Phases; p != nil {
		fmt.Fprintf(&line, " approval=%s queue=%s verification=%s merge=%s retries=%s", p.Approval, p.Queue, p.Verification, p.Merge, p.Retries)
	}
	if l.Run != "" || l.Phases != nil {
		line.WriteString(" run=" + l.Run)
	}
	if l.ID != "" || l.Phases != nil {
		line.WriteString(" landing=" + l.ID)
	}
	if l.Pulls != nil {
		fmt.Fprintf(&line, " pulls=%d", *l.Pulls)
	}
	if p := l.Proof; p != nil {
		fmt.Fprintf(&line, " trib=%s checked=%d", p.Build, p.Checked)
	}
	if l.Scope != "" {
		line.WriteString(" scope=" + l.Scope)
	}
	return line.String()
}

// ParseLanding reads a trailer value. The first word is always the branch.
// Incomplete phase or proof fields leave the rest of the record available.
func ParseLanding(value string) Landing {
	l := Landing{Together: 1}
	var phases LandingPhases
	durations := map[string]*time.Duration{
		"approval": &phases.Approval, "queue": &phases.Queue, "verification": &phases.Verification,
		"merge": &phases.Merge, "retries": &phases.Retries,
	}
	phasesLeft, phasesValid := len(durations)-1, true
	var sum time.Duration
	var proof LandingProof
	checked, proofValid := false, true
	for field := range strings.FieldsSeq(value) {
		if l.Branch == "" {
			l.Branch = field
			continue
		}
		name, value, _ := strings.Cut(field, "=")
		switch name {
		case "scope":
			l.Scope = value
		case "request":
			l.Request = value
		case "waited":
			waited, err := time.ParseDuration(value)
			l.Waited, l.Timed = waited, err == nil && waited >= 0
		case "together":
			if n, err := strconv.Atoi(value); err == nil {
				l.Together = n
			}
		case "run":
			l.Run = value
		case "landing":
			l.ID = value
		case "pulls":
			// Readers used the presence of this field to tell whether pulls were known.
			n, _ := strconv.Atoi(value)
			l.Pulls = &n
		case "trib":
			proofValid = proofValid && proof.Build == "" && value != ""
			proof.Build = value
		case "checked":
			n, err := strconv.Atoi(value)
			proofValid = proofValid && !checked && err == nil && n >= 0
			proof.Checked, checked = n, true
		default:
			dest, ok := durations[name]
			if !ok {
				continue
			}
			d, err := time.ParseDuration(value)
			if dest == nil || err != nil || d < 0 {
				phasesValid = false
				continue
			}
			*dest, durations[name] = d, nil
			if name != "retries" {
				phasesLeft--
				phasesValid = phasesValid && sum+d >= sum
				sum += d
			}
		}
	}
	if l.Timed && phasesValid && phasesLeft == 0 && sum == l.Waited && phases.Retries <= phases.Queue {
		l.Phases = &phases
	}
	if proofValid && checked && proof.Build != "" {
		l.Proof = &proof
	}
	return l
}
