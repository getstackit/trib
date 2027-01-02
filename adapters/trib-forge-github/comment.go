package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
)

// GitHub calls the same app "name[bot]" in REST and "name" in GraphQL.
func commentApp() string {
	return strings.TrimSuffix(strings.TrimSpace(os.Getenv(github.CommentVariable)), "[bot]")
}

const (
	commentMark = "<!-- trib:landing "
	approveBox  = "- [ ] Approve and land"
	cancelBox   = "- [ ] Cancel landing"
)

func (c comment) ours(app string) bool {
	return app != "" && c.User != nil && c.User.Type == "Bot" && strings.EqualFold(c.User.Login, app+"[bot]") && strings.HasPrefix(c.Body, commentMark)
}

func landingComment(req adapter.StatusRequest) string {
	// Keep names, failure messages and branch names out of Markdown.
	inline := func(s string) string {
		return "`" + strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "`", "'") + "`"
	}
	body := commentMark + req.Commit + " -->\n**TRIB** · " + inline(req.Description)
	if req.ApprovedBy != "" {
		body += " · Approved by " + inline(req.ApprovedBy)
	}
	switch req.Place {
	case adapter.PlaceOutside, adapter.PlaceApproval:
		body += "\n\n" + approveBox + " " + inline(req.Commit[:8])
	case adapter.PlaceLine, adapter.PlaceChecks:
		body += "\n\n" + cancelBox + " " + inline(req.Commit[:8])
	case adapter.PlaceBack:
		body += "\n\nComment `/trib retry` to queue these commits again."
	}
	return body + "\n\n[View queue](<" + req.URL + ">)"
}

// postProgress only changes this app's own comment. A late report for the previous
// head mustn't replace the controls for a newer push.
func postProgress(ctx context.Context, repo github.Repo, req adapter.StatusRequest, app string) error {
	var pull struct {
		github.Pull
		State string
	}
	if err := repo.Get(ctx, fmt.Sprintf("/pulls/%d", req.Number), &pull); err != nil {
		return err
	}
	landed := req.Place == adapter.PlaceLanded
	if pull.Head.SHA != req.Commit || pull.Head.Repo == nil || pull.Base.Repo == nil ||
		pull.Head.Repo.FullName == "" || pull.Head.Repo.FullName != pull.Base.Repo.FullName ||
		!landed && pull.State != "open" {
		return nil
	}
	path := fmt.Sprintf("/issues/%d/comments", req.Number)
	comments, err := github.List[comment](ctx, repo, path)
	if err != nil {
		return err
	}
	if pull.Draft && !landed {
		req.Place = "" // Remove any old checkbox while the pull request is a draft.
	}
	body := landingComment(req)
	data := map[string]string{"body": body}
	for _, c := range comments {
		if c.ours(app) {
			if c.Body == body {
				return nil
			}
			return repo.Send(ctx, http.MethodPatch, fmt.Sprintf("/issues/comments/%d", c.ID), data, nil)
		}
	}
	if landed || pull.Draft {
		return nil // Only start a conversation when there is something to do.
	}
	for _, c := range comments {
		if strings.HasPrefix(c.Body, commentMark) && c.User != nil && c.User.Type == "Bot" {
			return fmt.Errorf("found a landing comment by %s, check %s", c.User.Login, github.CommentVariable)
		}
	}
	var made comment
	if err := repo.Send(ctx, http.MethodPost, path, data, &made); err != nil {
		return err
	}
	if !made.ours(app) {
		return fmt.Errorf("the login that posted the comment doesn't match %s", github.CommentVariable)
	}
	return nil
}

// GitHub keeps the Markdown of each revision in diff. The comment author is always
// the app. Only the editor of the revision that ticked a box can have asked for it.
type revision struct {
	Diff     string
	EditedAt time.Time
	Editor   struct {
		Login string
		Kind  string `json:"__typename"`
	}
}

const commentHistory = `query($id:ID!, $after:String) {
  node(id:$id) {
    ... on IssueComment {
      userContentEdits(first:100, after:$after) {
        nodes { diff editedAt editor { login __typename } }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}`

// clicks reads all the edits, including requests that the app has since replaced
// with progress. Re-reading the same edit gives the same time, even after a restart.
func clicks(ctx context.Context, repo github.Repo, c comment, app, head string) ([]review, error) {
	var edits []revision
	var after *string
	for {
		var page struct {
			Data struct {
				Node struct {
					UserContentEdits struct {
						Nodes    []revision
						PageInfo struct {
							HasNextPage bool
							EndCursor   string
						}
					}
				}
			}
			Errors []struct{ Message string }
		}
		vars := map[string]any{"id": c.NodeID, "after": after}
		if err := repo.GraphQL(ctx, commentHistory, vars, &page); err != nil {
			return nil, err
		}
		if len(page.Errors) > 0 {
			return nil, fmt.Errorf("reading comment edits: %s", page.Errors[0].Message)
		}
		history := page.Data.Node.UserContentEdits
		if history.Nodes == nil {
			return nil, errors.New("missing comment edit history")
		}
		edits = append(edits, history.Nodes...)
		if !history.PageInfo.HasNextPage {
			break
		}
		if history.PageInfo.EndCursor == "" || after != nil && *after == history.PageInfo.EndCursor {
			return nil, errors.New("missing next page of comment edits")
		}
		after = &history.PageInfo.EndCursor
	}
	slices.Reverse(edits) // newest first from GitHub
	var requests []review
	for i := 1; i < len(edits); i++ {
		prev, edit := edits[i-1], edits[i]
		if prev.Editor.Kind != "Bot" || !strings.EqualFold(prev.Editor.Login, app) ||
			edit.Editor.Kind != "User" || edit.Editor.Login == "" || edit.EditedAt.IsZero() {
			continue
		}
		if cmd := ticked(prev.Diff, edit.Diff, head); cmd != "" {
			requests = append(requests, review{User: &github.User{Login: edit.Editor.Login, Type: "User"}, State: "COMMENTED", Body: "/trib " + cmd, Commit: head, Time: edit.EditedAt})
		}
	}
	return requests, nil
}

func ticked(before, after, head string) string {
	before = strings.ReplaceAll(before, "\r\n", "\n")
	after = strings.ReplaceAll(after, "\r\n", "\n")
	if !commitID.MatchString(head) || !strings.HasPrefix(before, commentMark+head+" -->\n") {
		return ""
	}
	for box, cmd := range map[string]string{approveBox: askLand, cancelBox: askCancel} {
		line := "\n" + box + " `" + head[:8] + "`\n"
		if prefix, suffix, ok := strings.Cut(before, line); ok {
			for _, mark := range []string{"[x]", "[X]"} {
				if after == prefix+strings.Replace(line, "[ ]", mark, 1)+suffix {
					return cmd
				}
			}
		}
	}
	return ""
}
