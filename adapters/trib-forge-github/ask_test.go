package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

func TestAsks(t *testing.T) {
	for text, want := range map[string]string{
		"@trib-bot land": "land", "@Trib-Bot Land.\r\n": "land", "/trib land": "land", "@trib-bot, land!": "land", "@trib-bot: retry": "retry",
		"Looks good to me.\n\n@trib-bot land\n\nThanks!": "land", "/trib cancel": "cancel", "/trib land\n/trib cancel": "cancel",
		"": "", "land": "", "@trib-bot": "", "@trib-bot land once the tests pass": "", "don't @trib-bot land": "", "@trib-bot please land": "",
		"> @trib-bot land\n\nWhy?": "", "`@trib-bot land`": "", "```\n@trib-bot land\n```": "", "````\n```\n/trib land\n````": "", "    /trib land": "",
		"~~~\nx\n~~~\n/trib land": "land", "@trib-bots land": "", "@somebody land": "", "/tribe land": "", "/trib merge": "",
	} {
		if got := asks(text, "trib-bot"); got != want {
			t.Errorf("%q asks for %q, not %q", text, got, want)
		}
	}
	t.Setenv(botVariable, "@Our-Bot")
	if asks("@our-bot land", botName()) != "land" || asks("@trib-bot land", botName()) != "" {
		t.Error("the bot has another name here")
	}
}

// says is a comment of somebody, a number of minutes after 10.
func says(minute int, who, text string) string {
	return fmt.Sprintf(`{"user": {"login": %q, "type": "User"}, "body": %q, "created_at": "2026-12-28T10:%02d:00Z"}`, who, text, minute)
}

func TestAskedInComments(t *testing.T) {
	at := func(minute int) time.Time { return time.Date(2026, 12, 28, 10, minute, 0, 0, time.UTC) }
	button := `{"user": {"login": "ann", "type": "User"}, "state": "%s", "body": %q, "commit_id": "c7", "submitted_at": "2026-12-28T10:%02d:00Z"}`
	for name, tc := range map[string]struct {
		mode, reviews    string
		comments         []string
		submit           bool
		approvals        string
		cancelled, again time.Time
	}{
		"land":                       {comments: []string{says(1, "ann", "@trib-bot land")}, submit: true, approvals: "ann", again: at(1)},
		"somebody who can't push":    {comments: []string{says(1, "eve", "@trib-bot land"), says(2, "eve", "@trib-bot cancel")}},
		"cancel":                     {mode: "approved", comments: []string{says(1, "ann", "approved"), says(2, "ann", "/trib cancel")}, approvals: "ann", cancelled: at(2)},
		"cancel by somebody else":    {comments: []string{says(1, "ann", "/trib land"), says(2, "bo", "/trib cancel")}, approvals: "ann", cancelled: at(2), again: at(1)},
		"land after a cancel":        {comments: []string{says(1, "ann", "/trib cancel"), says(2, "ann", "/trib land")}, submit: true, approvals: "ann", cancelled: at(1), again: at(2)},
		"approved after a cancel":    {mode: "approved", comments: []string{says(1, "ann", "/trib cancel"), says(2, "ann", "approved")}, submit: true, approvals: "ann", cancelled: at(1)},
		"only approved after that":   {comments: []string{says(0, "bo", "/trib land"), says(1, "ann", "/trib cancel"), says(2, "ann", "approved")}, approvals: "bo ann", cancelled: at(1), again: at(0)},
		"retry":                      {comments: []string{says(1, "bo", "@trib-bot retry")}, again: at(1)},
		"land in an approval":        {reviews: fmt.Sprintf(button, "APPROVED", "/trib land", 1), submit: true, approvals: "ann", again: at(1)},
		"land while asking for more": {reviews: fmt.Sprintf(button, "CHANGES_REQUESTED", "/trib land", 1), approvals: "-ann"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(adapter.PrivatePrefix+"GITHUB_SUBMIT", tc.mode)
			data := maps.Clone(answers)
			data["/pulls/7/reviews"], data["/issues/7/comments"] = "["+tc.reviews+"]", "["+strings.Join(tc.comments, ",")+"]"
			data["/collaborators/ann/permission"], data["/collaborators/bo/permission"] = `{"permission": "admin"}`, `{"permission": "write"}`
			data["/collaborators/eve/permission"] = `{"permission": "read"}`
			got, err := answer(t.Context(), serve(t, data), adapter.PullsRequest{Target: "main", Branches: []string{"work"}})
			if err != nil || len(got.Pulls) != 1 {
				t.Fatal(got, err)
			}
			p := got.Pulls[0]
			var by []string
			for _, r := range p.Reviews {
				by = append(by, map[string]string{adapter.Changes: "-"}[r.Says]+r.By)
			}
			if p.Submit != tc.submit || !p.Cancelled.Equal(tc.cancelled) || !p.Again.Equal(tc.again) || !slices.Equal(by, strings.Fields(tc.approvals)) {
				t.Errorf("got %+v", p)
			}
		})
	}
}
