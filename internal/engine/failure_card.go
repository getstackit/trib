package engine

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// FailureCard is a compact description of a single break. Request identifies
// the handover, even if another request has the same commit. Owner and agent
// describe who made the work, not who has agreed to fix it.
type FailureCard struct {
	Version   int       `json:"version"`
	Kind      string    `json:"kind"`
	Request   RequestID `json:"request,omitempty"`
	Commit    string    `json:"commit,omitempty"`
	Reason    Reason    `json:"reason,omitempty"`
	Stage     string    `json:"stage,omitempty"`
	Branch    string    `json:"branch,omitempty"`
	Owner     string    `json:"owner,omitempty"`
	Agent     string    `json:"agent,omitempty"`
	Session   string    `json:"session,omitempty"`
	Check     string    `json:"check,omitempty"`
	Test      string    `json:"test,omitempty"`
	Why       string    `json:"why"`
	Next      string    `json:"next,omitempty"`
	Reproduce []string  `json:"reproduce,omitempty"`
	Output    string    `json:"output,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
}

func (e *Explanation) Cards() []FailureCard {
	cards := make([]FailureCard, len(e.Breaks))
	for i, b := range e.Breaks {
		cards[i] = b.Card()
	}
	return cards
}

const cardLimit = 2048

// Checkout errors arrive in Why, while checks print to Output. Git redraws
// progress with carriage returns and can fill either field before the error.
var gitProgress = regexp.MustCompile(`(^|[\r\n])(?:Updating files|Checking out files|Filtering content):[ \t]*[0-9]+%[^\r\n]*`)

func withoutProgress(s string) string {
	return gitProgress.ReplaceAllString(s, "")
}

// Card keeps identifiers and reproduction commands whole. Reserve space for
// the truncation flag and measure after escaping, just as the CLI writes it.
func (b Break) Card() FailureCard {
	c := FailureCard{Version: 1, Kind: b.Kind, Request: b.Request, Commit: b.Commit, Reason: b.reason, Truncated: true}
	size := func() int {
		data, _ := json.Marshal(c)
		return len(data)
	}
	c.Why = withoutProgress(b.Why)
	// Keep the operation and the final diagnostic on multiline errors.
	if first, end, lines := strings.Cut(c.Why, "\n"); lines && size() > cardLimit/2 {
		c.Why = first + "\n[...]\n" + end
		for size() > cardLimit/2 && len(end) > 0 {
			end = end[(len(end)+1)/2:]
			c.Why = first + "\n[...]\n" + strings.ToValidUTF8(end, "")
		}
	}
	for size() > cardLimit/2 && len(c.Why) > 0 {
		c.Why = strings.ToValidUTF8(c.Why[:len(c.Why)/2], "")
	}
	truncated := c.Why != b.Why
	add := func(field *string, value string) {
		if value == "" {
			return
		}
		*field = value
		if size() > cardLimit {
			*field = ""
			truncated = true
		}
	}
	add(&c.Branch, b.Branch)
	add(&c.Stage, b.Stage)
	if len(b.Checks) > 0 {
		add(&c.Check, b.Checks[0].Name)
		if tests := b.Checks[0].Tests; len(tests) > 0 {
			add(&c.Test, tests[0])
			truncated = truncated || len(tests) > 1
		}
		truncated = truncated || len(b.Checks) > 1
	}
	add(&c.Owner, b.makers.or(b.Author).Person)
	if len(b.makers.Agents) > 0 {
		add(&c.Agent, b.makers.Agents[0].Name)
		if c.Agent != "" {
			add(&c.Session, b.makers.Agents[0].Session)
		}
	}
	add(&c.Next, b.Next)
	c.Reproduce = b.Reproduce
	if size() > cardLimit {
		c.Reproduce = nil
		truncated = true
	}
	c.Output = withoutProgress(b.Output)
	truncated = truncated || c.Output != b.Output
	for size() > cardLimit && len(c.Output) > 0 {
		start := (len(c.Output) + 1) / 2
		for start < len(c.Output) && !utf8.RuneStart(c.Output[start]) {
			start++
		}
		c.Output = c.Output[start:]
		truncated = true
	}
	c.Truncated = truncated
	return c
}
