package main

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
)

// What people can ask for in a comment, after the name of the bot or /trib.
const (
	askLand   = "land"   // approve it, and queue it
	askCancel = "cancel" // take it out of the queue
	askRetry  = "retry"  // queue what was handed back once more, as it is
)

// botVariable has the name that people address, without the @. Nothing has to go by that name on
// GitHub, but if somebody else does, they hear about each comment.
const botVariable = adapter.PrivatePrefix + "GITHUB_BOT"

func botName() string {
	return strings.ToLower(strings.TrimPrefix(cmp.Or(strings.TrimSpace(os.Getenv(botVariable)), "trib-bot"), "@"))
}

// asks returns the last thing that a text asks trib for, or nothing. That has to be all there is
// in its line, because "@trib-bot land once the tests pass" asks for something else, and somebody
// who quotes a comment or shows one in a block of code asks for nothing.
func asks(text, bot string) (wants string) {
	fence := ""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if mark := fenceOf(line); fence != "" {
			if mark != "" && strings.HasPrefix(mark, fence) {
				fence = ""
			}
			continue
		} else if mark != "" {
			fence = mark
			continue
		}
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			continue
		}
		words := strings.Fields(strings.ToLower(line))
		if len(words) != 2 || words[0] != "/trib" && strings.TrimRight(words[0], ",:") != "@"+bot {
			continue
		}
		switch word := strings.TrimRight(words[1], ".!"); word {
		case askLand, askCancel, askRetry:
			wants = word
		}
	}
	return wants
}

// fenceOf returns the marks that begin or end a block of code, or nothing.
func fenceOf(line string) string {
	line = strings.TrimSpace(line)
	for _, mark := range []string{"`", "~"} {
		if n := len(line) - len(strings.TrimLeft(line, mark)); n >= 3 {
			return line[:n]
		}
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
func whatWasAsked(all []review, bot string, trusted func(login string) bool) (a asked) {
	for _, r := range all {
		if !r.byPerson() || !trusted(r.User.Login) {
			continue
		}
		switch r.asks(bot) {
		case askLand:
			a.land, a.stop, a.again = true, false, r.Time
		case askRetry:
			a.again = r.Time
		case askCancel:
			a.land, a.stop, a.cancel = false, true, r.Time
		default:
			if r.approves() {
				a.stop = false
			}
		}
	}
	return a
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
