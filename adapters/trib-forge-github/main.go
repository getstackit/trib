// Command trib-forge-github tells trib which pull requests are open on GitHub, and who
// approved which commit.
//
// It works on the repository that the remote's URL leads to, or on GH_REPO if that is
// set, as [HOST/]OWNER/REPO. For a private repository it needs a token that can read
// pull requests, in TRIB_ADAPTER_GITHUB_TOKEN, GH_TOKEN or GITHUB_TOKEN. It writes commit statuses only when explicitly asked.
//
// It also reads GitHub's webhooks, which have to be signed with the secret in
// TRIB_ADAPTER_GITHUB_WEBHOOK_SECRET.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/adapters/internal/github"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// atOnce is how many requests to GitHub run at the same time.
const atOnce = 8

// review is the part of a review that matters here. See
// https://docs.github.com/en/rest/pulls/reviews.
type review struct {
	User   *github.User
	State  string // APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED or PENDING
	Body   string
	Commit string    `json:"commit_id"`
	Time   time.Time `json:"submitted_at"`
}

// comment is the same for an ordinary comment, which isn't about any commit. See
// https://docs.github.com/en/rest/issues/comments.
type comment struct {
	ID     int64
	NodeID string `json:"node_id"`
	User   *github.User
	Body   string
	// Editing a comment doesn't change this, so it can't move an approval to newer work.
	Time time.Time `json:"created_at"`
}

// approves says whether a text approves a pull request. GitHub doesn't let its author press
// the button, which would leave a person whose agents work under their own name without
// any way to approve. Without the slash there can't be anything else in the text, because
// "approved once the tests pass" isn't an approval.
func approves(body string) bool {
	words := strings.Fields(body)
	if len(words) == 0 {
		return false
	}
	word := strings.TrimRight(strings.ToLower(words[0]), ".!")
	approval := word == "/approve" || word == "/approved" || len(words) == 1 && (word == "approve" || word == "approved")
	if !approval {
		return false
	}
	source := []byte(body)
	first := commentParser.Parse(text.NewReader(source)).FirstChild()
	if first == nil || first.Kind() != ast.KindParagraph {
		return false
	}
	plain, ok := first.FirstChild().(*ast.Text)
	return ok && !plain.IsRaw() && strings.HasPrefix(string(plain.Segment.Value(source)), strings.TrimRight(words[0], ".!"))
}

func main() { adapter.ForgeWithObstacles(pulls, news, status, obstacles) }

func pulls(ctx context.Context, req adapter.PullsRequest) (adapter.PullsAnswer, error) {
	repo, err := github.Open(ctx, req.Remote)
	if err != nil {
		return adapter.PullsAnswer{}, err
	}
	return answer(ctx, repo, req)
}

func answer(ctx context.Context, repo github.Repo, req adapter.PullsRequest) (a adapter.PullsAnswer, err error) {
	if repo.Web != "" {
		a.CommitURL = repo.Web + "/commit/" + adapter.CommitMark
		base := strings.Split(req.Target, "/")
		for i, part := range base {
			base[i] = url.PathEscape(part)
		}
		a.NewPullURL = repo.Web + "/compare/" + strings.Join(base, "/") + "...{branch}?expand=1&title={title}"
	}
	open, err := repo.OpenPulls(ctx)
	if err != nil {
		return a, err
	}
	var chosen []github.Pull
	var rest []string
	for _, name := range req.Branches {
		if p := choose(github.Of(open, name), req.Target); p != nil {
			chosen = append(chosen, *p)
		} else {
			rest = append(rest, name)
		}
	}
	if len(rest) > 0 {
		if a.Closed, err = closedPulls(ctx, repo, rest); err != nil {
			return a, err
		}
	}
	bot, app := botName(), commentApp()
	heard := make([][]review, len(chosen))
	said := make([][]adapter.Review, len(chosen))
	if err := each(ctx, len(chosen), func(ctx context.Context, i int) error {
		reviews, err := github.List[review](ctx, repo, fmt.Sprintf("/pulls/%d/reviews", chosen[i].Number))
		if err != nil {
			return err
		}
		comments, err := github.List[comment](ctx, repo, fmt.Sprintf("/issues/%d/comments", chosen[i].Number))
		if err != nil {
			return err
		}
		for _, c := range comments {
			if c.ours(app) {
				requests, err := clicks(ctx, repo, c, app, chosen[i].Head.SHA)
				if err != nil {
					return err
				}
				reviews = append(reviews, requests...)
				continue
			}
			reviews = append(reviews, review{User: c.User, State: "COMMENTED", Body: c.Body, Time: c.Time})
		}
		slices.SortStableFunc(reviews, func(a, b review) int { return a.Time.Compare(b.Time) })
		heard[i], said[i] = reviews, lastWords(reviews, bot)
		return nil
	}); err != nil {
		return a, err
	}
	// Anyone can approve a pull request in a public repository.
	var people []string
	for i, reviews := range said {
		who := speakers(heard[i], bot)
		for _, r := range reviews {
			who = append(who, r.By)
		}
		for _, name := range who {
			if !slices.Contains(people, name) {
				people = append(people, name)
			}
		}
	}
	trusted := make([]bool, len(people))
	if err := each(ctx, len(people), func(ctx context.Context, i int) (err error) {
		trusted[i], err = canPush(ctx, repo, people[i])
		return err
	}); err != nil {
		return a, err
	}
	mayPush := func(login string) bool {
		i := slices.Index(people, login)
		return i >= 0 && trusted[i]
	}
	a.Pulls = []adapter.Pull{}
	mode := os.Getenv(adapter.PrivatePrefix + "GITHUB_SUBMIT")
	for i, p := range chosen {
		author := ""
		if p.User != nil {
			author = p.User.Login
		}
		asked := whatWasAsked(heard[i], bot, mayPush, p.Head.SHA, req.Observed[p.Head.Ref], req.ObservedAt)
		submit := mode == "approved" || mode == "label" && slices.ContainsFunc(p.Labels, func(l struct{ Name string }) bool { return l.Name == "trib:land" })
		submit = (submit || asked.land) && !asked.stop
		a.Pulls = append(a.Pulls, adapter.Pull{Submit: submit, Cancelled: asked.cancel, Again: asked.again, Head: p.Head.SHA, Branch: p.Head.Ref, Into: p.Base.Ref, Number: p.Number, Title: p.Title, URL: p.HTMLURL, Author: author, Draft: p.Draft, Stacked: p.Stack != nil,
			Reviews: slices.DeleteFunc(said[i], func(r adapter.Review) bool { return !mayPush(r.By) })})
	}
	return a, nil
}

func closedPulls(ctx context.Context, repo github.Repo, branches []string) ([]adapter.Pull, error) {
	recent, more, err := repo.NewestClosedPulls(ctx)
	if err != nil {
		return nil, err
	}
	latest := make([]adapter.Pull, len(branches))
	if err := each(ctx, len(branches), func(ctx context.Context, i int) error {
		branch := branches[i]
		of := github.Of(recent, branch)
		if len(of) == 0 && more {
			history, err := repo.ClosedPullsFrom(ctx, branch)
			if err != nil {
				return err
			}
			of = github.Of(history, branch)
		}
		if len(of) > 0 {
			p := slices.MaxFunc(of, func(a, b github.Pull) int { return a.Number - b.Number })
			latest[i] = adapter.Pull{Head: p.Head.SHA, Branch: p.Head.Ref, Into: p.Base.Ref, Number: p.Number, Title: p.Title, URL: p.HTMLURL, Ended: p.Closed, Merged: !p.Merged.IsZero()}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if found := slices.DeleteFunc(latest, func(p adapter.Pull) bool { return p.Number == 0 }); len(found) > 0 {
		return found, nil
	}
	return nil, nil
}

// choose picks the pull request that counts for a branch: the one into the target, or
// else the newest.
func choose(pulls []github.Pull, target string) *github.Pull {
	if len(pulls) == 0 {
		return nil
	}
	return &pulls[max(0, slices.IndexFunc(pulls, func(p github.Pull) bool { return p.Base.Ref == target }))]
}

// lastWords returns what each person last decided. The reviews are oldest first.
func lastWords(all []review, bot string) (last []adapter.Review) {
	for _, r := range all {
		if !r.byPerson() {
			continue
		}
		says := ""
		switch r.State {
		case "APPROVED":
			says = adapter.Approved
		case "CHANGES_REQUESTED":
			says = adapter.Changes
		case "DISMISSED":
		case "COMMENTED":
			if !r.approves() && r.asks(bot) != askLand {
				continue
			}
			says = adapter.Approved
		default:
			continue
		}
		last = slices.DeleteFunc(last, func(l adapter.Review) bool { return l.By == r.User.Login })
		if says != "" {
			word := adapter.Review{By: r.User.Login, Says: says, Commit: r.Commit}
			if r.Commit == "" {
				word.Time = r.Time
			}
			last = append(last, word)
		}
	}
	return last
}

func canPush(ctx context.Context, repo github.Repo, login string) (bool, error) {
	var has struct{ Permission string }
	err := repo.Get(ctx, "/collaborators/"+url.PathEscape(login)+"/permission", &has)
	if errors.Is(err, github.ErrNotFound) {
		return false, nil
	}
	return has.Permission == "admin" || has.Permission == "write", err
}

// each calls something for every number below n, a few at a time, and returns the first
// error.
func each(ctx context.Context, n int, do func(context.Context, int) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	slots := make(chan struct{}, atOnce)
	var wg sync.WaitGroup
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			if err := do(ctx, i); err != nil {
				stop(err)
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}
