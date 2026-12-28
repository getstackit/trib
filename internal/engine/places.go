package engine

import "strings"

// Place is where work can be on its way to the branch. What it is called is said here only:
// the page, the commands and the terminal view all take the names from this.
type Place struct {
	Key  string // what the page's code calls it
	Name string
	One  string // what is said of a single piece of work there, if that isn't the name
	// Listed says that the page has a list of what is there, at an address made of the name.
	Listed bool
	// Former are the addresses it had under other names. Links to those still work, so add the old
	// one when you change a name.
	Former []string
}

// Run `go generate ./internal/server` after a change to these, which tells the page.
var (
	PlaceProgress = Place{Key: "drafts", Name: "in progress", Listed: true}
	PlaceReturned = Place{Key: "back", Name: "handed back", Listed: true}
	PlaceReview   = Place{Key: "review", Name: "to approve", Listed: true}
	PlaceQueued   = Place{Key: "line", Name: "queued", Listed: true}
	PlaceHeld     = Place{Key: "held", Name: "held"} // the page lists it with what is queued
	PlaceAside    = Place{Key: "aside", Name: "set aside", Listed: true}
	PlaceAhead    = Place{Key: "ahead", Name: "checking ahead", Listed: true}
	PlaceTriage   = Place{Key: "recovery", Name: "triaging", Listed: true, Former: []string{"finding-the-cause"}}
	PlaceLanding  = Place{Key: "checking", Name: "landing", One: "being checked", Listed: true}
)

// Places lists them all, in the order in which the page has them.
func Places() []Place {
	return []Place{PlaceProgress, PlaceReturned, PlaceReview, PlaceQueued, PlaceHeld, PlaceAside, PlaceAhead, PlaceTriage, PlaceLanding}
}

// Piece is what is said of a single piece of work there.
func (p Place) Piece() string {
	if p.One != "" {
		return p.One
	}
	return p.Name
}

// Path is the address of its list on the page.
func (p Place) Path() string {
	return strings.ReplaceAll(p.Name, " ", "-")
}

// Text is what people read for a state. The state itself is for programs, and never changes.
func (s QueueState) Text() string {
	switch s {
	case QueueStateWaiting:
		return PlaceQueued.Piece()
	case QueueStateHeld:
		return PlaceHeld.Piece()
	case QueueStateChecking:
		return PlaceLanding.Piece()
	case QueueStateReturned:
		return PlaceReturned.Piece()
	}
	return string(s)
}
