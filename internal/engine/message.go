package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// mostMessages is how many commits of what landed at once the page gets.
const mostMessages = 50

// Message is what a commit says about itself, and which checks it brought evidence for.
type Message struct {
	SHA      string   `json:"sha"`
	Title    string   `json:"title"`
	Body     string   `json:"body,omitempty"` // without its trailers
	Evidence []string `json:"evidence,omitempty"`
}

// Messages returns what a commit says. That of a merge is only its title, so for one it is what
// the commits say that it brought, newest first.
func (t *Reader) Messages(ctx context.Context, target, hash string) ([]Message, error) {
	commit, err := t.codeCommit(t.Here(target), hash)
	if err != nil {
		return nil, err
	}
	parents, err := t.repo.git("rev-list", "--parents", "-n", "1", commit)
	if err != nil {
		return nil, err
	}
	of := []string{"-1", commit}
	if all := strings.Fields(parents); len(all) > 2 {
		of = []string{"--no-merges", fmt.Sprint("--max-count=", mostMessages), commit, "^" + all[1]}
	}
	out, err := t.repo.commands().Run(ctx, append([]string{"log", "--format=%H%x00%s%x00%b%x00%(trailers)%x01"}, of...)...)
	if err != nil {
		return nil, err
	}
	messages := []Message{}
	for entry := range strings.SplitSeq(out, "\x01") {
		f := strings.Split(strings.TrimSpace(entry), "\x00")
		if len(f) != 4 {
			continue
		}
		m := Message{SHA: f[0], Title: f[1]}
		trailers := strings.TrimSpace(f[3])
		m.Body = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(f[2]), trailers))
		for _, e := range parseTrailers(trailers) {
			if !slices.Contains(m.Evidence, e.check) {
				m.Evidence = append(m.Evidence, e.check)
			}
		}
		messages = append(messages, m)
	}
	return messages, nil
}
