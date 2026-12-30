// Command trib-hook-release-notes adds the work TRIB released to the notes on GitHub.
// It runs in TRIB's watcher image. Other projects can install their own promoted hook.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"unicode"

	"github.com/getstackit/trib/adapters/internal/github"
)

type change struct{ SHA, Title, Branch, Gone string }
type release struct {
	ID, State, Commit, From, URL, Unknown string
	With                                  map[string]string
	Changes                               []change
}

func main() {
	retry := flag.String("retry", "", "promotion id to retry from a clone")
	draft := flag.Bool("preview", false, "print notes for a release review from trib promote -json release on stdin")
	flag.Parse()
	var err error
	switch {
	case *draft && *retry != "":
		err = errors.New("choose either -preview or -retry")
	case *draft:
		err = preview(os.Stdin, os.Stdout)
	default:
		err = run(context.Background(), os.Stdin, *retry)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Preview uses the review only. It needs neither credentials nor a release on GitHub.
func preview(input io.Reader, out io.Writer) error {
	var review struct {
		Stage, From string
		To          change
		Back        bool
		Changes     []change
	}
	if err := json.NewDecoder(input).Decode(&review); err != nil {
		return err
	}
	if review.Stage != "release" || review.To.SHA == "" || review.Back {
		return errors.New("expected a forward release review from trib promote -json release")
	}
	r := release{From: review.From, Commit: review.To.SHA, Changes: review.Changes}
	_, err := fmt.Fprintln(out, summary("https://github.com/getstackit/trib", r))
	return err
}

func run(ctx context.Context, input io.Reader, retry string) error {
	var event struct{ Event, Stage, ID, Branch string }
	args := []string{"releases", "-json"}
	if retry == "" {
		if err := json.NewDecoder(input).Decode(&event); err != nil {
			return err
		}
		if event.Event != "promoted" || event.Stage != "release" {
			return nil
		}
		// The watcher just recorded the promotion. Don't fetch in its working copy.
		args = append(args, "-local", "-ref", event.Branch)
	} else {
		event.ID = retry
		args = append(args, "-n", "1000")
	}
	cmd := exec.CommandContext(ctx, "trib", append(args, "release")...)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return err
	}
	var report struct{ Releases []release }
	if err := json.Unmarshal(data, &report); err != nil {
		return err
	}
	for _, r := range report.Releases {
		if event.ID != "" && r.ID == event.ID && r.State == "done" {
			repo, err := github.Open(ctx, "origin")
			if err != nil {
				return err
			}
			return update(ctx, repo, r)
		}
	}
	return fmt.Errorf("no successful release with promotion id %q", event.ID)
}

const marker = "<!-- trib:changes -->"

var stable = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

func update(ctx context.Context, repo github.Repo, r release) error {
	tag := "v" + strings.TrimPrefix(strings.TrimSpace(r.With["stable_version"]), "v")
	if !stable.MatchString(tag) {
		return errors.New("missing stable release version")
	}
	var published struct {
		ID    int64
		Body  string
		URL   string `json:"html_url"`
		Draft bool
	}
	if err := repo.Get(ctx, "/releases/tags/"+tag, &published); err != nil {
		return err
	}
	if published.Draft || published.ID <= 0 || r.URL == "" || r.URL != published.URL {
		return fmt.Errorf("release %s does not match promotion %s", tag, r.ID)
	}
	// A retry after a lost response must leave subsequent edits alone.
	if strings.Contains(published.Body, marker) {
		return nil
	}
	body := strings.TrimSpace(published.Body + "\n\n" + summary(repo.Web, r))
	return repo.Send(ctx, http.MethodPatch, fmt.Sprintf("/releases/%d", published.ID), map[string]string{"body": body}, nil)
}

var subject = regexp.MustCompile(`^([a-z]+)(?:\([^)]+\))?(!?):\s`)

func section(c change) string {
	kind, _, _ := strings.Cut(c.Branch, "/")
	if match := subject.FindStringSubmatch(strings.ToLower(c.Title)); match != nil {
		if match[2] == "!" {
			return "Breaking changes"
		}
		kind = match[1]
	}
	switch kind {
	case "breaking":
		return "Breaking changes"
	case "feat":
		return "Features"
	case "fix":
		return "Fixes"
	}
	return "Other changes"
}

func summary(web string, r release) string {
	var out strings.Builder
	fmt.Fprint(&out, marker+"\n## What’s in this release")
	// Keep this readable even for the first release after hundreds of changes.
	if r.Unknown == "" {
		groups := make(map[string][]change)
		count := 0
		for _, c := range r.Changes {
			if c.Gone != "" {
				continue
			}
			if count == 20 {
				break
			}
			key := section(c)
			groups[key] = append(groups[key], c)
			count++
		}
		for _, key := range []string{"Breaking changes", "Features", "Fixes", "Other changes"} {
			if len(groups[key]) == 0 {
				continue
			}
			fmt.Fprintf(&out, "\n\n### %s\n", key)
			for _, c := range groups[key] {
				title := strings.Join(strings.Fields(c.Title), " ")
				if len([]rune(title)) > 180 {
					title = string([]rune(title)[:180]) + "…"
				}
				// Treat a commit subject as text, even if it looks like Markdown or a mention.
				title = strings.Map(func(c rune) rune {
					if c == '`' {
						return '’'
					}
					if unicode.IsControl(c) {
						return -1
					}
					return c
				}, title)
				fmt.Fprintf(&out, "\n- [%.8s](%s/commit/%s) `%s`", c.SHA, web, c.SHA, title)
			}
		}
	}
	if r.From != "" && r.From != r.Commit {
		fmt.Fprintf(&out, "\n\n[All changes](%s/compare/%s...%s)", web, r.From, r.Commit)
	} else {
		fmt.Fprintf(&out, "\n\n[Released commit](%s/commit/%s)", web, r.Commit)
	}
	return out.String()
}
