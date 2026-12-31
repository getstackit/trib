package adapter

import (
	"encoding/json"
	"time"
)

// FixRequest asks an installed dispatcher to start one repair. Request is
// the idempotency key. Card is the same object as in trib explain -compact.
type FixRequest struct {
	Version int             `json:"version"`
	Ask     string          `json:"ask"`
	Target  string          `json:"target"`
	Branch  string          `json:"branch"`
	Commit  string          `json:"commit"`
	Request string          `json:"request"`
	Owner   string          `json:"owner"`
	Until   time.Time       `json:"until"`
	Card    json.RawMessage `json:"card"`
}

type FixAnswer struct {
	Accepted bool `json:"accepted"`
}

func (FixAnswer) needs() string { return "accepted" }
func (FixAnswer) check() error  { return nil }
