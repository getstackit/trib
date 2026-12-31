package main

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// What people can ask for in a comment, after the name of the bot or /trib.
const (
	askLand   = "land"   // approve it, and queue it
	askCancel = "cancel" // take it out of the queue
	askRetry  = "retry"  // queue what was handed back once more, as it is
)

var commentParser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

// botVariable has the name that people address, without the @. Nothing has to go by that name on
// GitHub, but if somebody else does, they hear about each comment.
const botVariable = adapter.PrivatePrefix + "GITHUB_BOT"

func botName() string {
	return strings.ToLower(strings.TrimPrefix(cmp.Or(strings.TrimSpace(os.Getenv(botVariable)), "trib-bot"), "@"))
}

// asks returns the last thing that a text asks trib for, or nothing. That has to be all there is
// in its line, because "@trib-bot land once the tests pass" asks for something else, and somebody
// who quotes a comment or shows one in a block of code asks for nothing.
func asks(body, bot string) (wants string) {
	lower := strings.ToLower(body)
	if !strings.Contains(lower, "/trib") && !strings.Contains(lower, "@"+bot) {
		return ""
	}
	source := []byte(body)
	doc := commentParser.Parse(text.NewReader(source))
	for block := doc.FirstChild(); block != nil; block = block.NextSibling() {
		if block.Kind() != ast.KindParagraph {
			continue
		}
		for node := block.FirstChild(); node != nil; node = node.NextSibling() {
			plain, ok := node.(*ast.Text)
			if !ok || plain.IsRaw() {
				continue
			}
			// Markdown can divide a command between several text nodes. Check the whole
			// source line when its first word is in the paragraph's plain text.
			start := plain.Segment.Start
			for start > 0 && plain.Segment.Start-start < 4 && body[start-1] == ' ' {
				start--
			}
			if start > 0 && body[start-1] != '\n' {
				continue
			}
			line, _, _ := strings.Cut(body[start:], "\n")
			first := strings.TrimLeft(line, " ")
			indent := len(line) - len(first)
			if indent >= 4 || strings.HasPrefix(first, "\t") || plain.Segment.Stop <= start+indent {
				continue
			}
			if word := command(first, bot); word != "" {
				wants = word
			}
		}
	}
	return wants
}

func command(line, bot string) string {
	words := strings.Fields(strings.ToLower(line))
	if len(words) != 2 || words[0] != "/trib" && strings.TrimRight(words[0], ",:") != "@"+bot {
		return ""
	}
	switch word := strings.TrimRight(words[1], ".!"); word {
	case askLand, askCancel, askRetry:
		return word
	}
	return ""
}

// asked is what people said on a pull request about landing it, in all.
type asked struct {
	land   bool      // somebody asked for that, and nobody cancelled it since
	stop   bool      // somebody cancelled it, and nobody approved it or asked for it since
	cancel time.Time // when somebody last did
	again  time.Time // when somebody last asked for it to land, or to be tried again
}

// whatWasAsked goes through what people said, oldest first. Only those who may push count.
func whatWasAsked(all []review, bot string, trusted func(login string) bool, head string, seen adapter.ObservedHead, observedAt time.Time) (a asked) {
	for _, r := range all {
		if !r.byPerson() || !trusted(r.User.Login) {
			continue
		}
		if r.approves() {
			a.stop = false
		}
		switch r.asks(bot) {
		case askLand:
			if r.atHead(head, seen, observedAt) {
				a.land, a.stop, a.again = true, false, r.Time
			}
		case askRetry:
			if r.atHead(head, seen, observedAt) {
				a.again = r.Time
			}
		case askCancel:
			a.land, a.stop, a.cancel = false, true, r.Time
		}
	}
	return a
}

func (r review) atHead(head string, seen adapter.ObservedHead, observedAt time.Time) bool {
	if head == "" {
		return false
	}
	if r.Commit != "" {
		return r.Commit == head
	}
	return seen.Commit == head && !seen.Since.IsZero() && !r.Time.Before(seen.Since) && !r.Time.After(observedAt)
}

func (r review) byPerson() bool { return r.User != nil && r.User.Type == "User" }

// asks leaves out a review that asks for changes, whatever else it says.
func (r review) asks(bot string) string {
	if r.State != "COMMENTED" && r.State != "APPROVED" {
		return ""
	}
	return asks(r.Body, bot)
}

func (r review) approves() bool {
	return r.State == "APPROVED" || r.State == "COMMENTED" && approves(r.Body)
}

// speakers returns whose word matters, each once.
func speakers(all []review, bot string) (who []string) {
	for _, r := range all {
		if r.byPerson() && r.asks(bot) != "" && !slices.Contains(who, r.User.Login) {
			who = append(who, r.User.Login)
		}
	}
	return who
}
