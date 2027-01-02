package engine

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Attribution separates the author of the queried commit from everyone who
// contributed to the landing that first brought it onto the target.
type Attribution struct {
	Commit string `json:"commit"`
	Author string `json:"author"`
	Makers
	State        string       `json:"state"`
	Landing      *Landing     `json:"landing,omitempty"`
	Contributors *Makers      `json:"contributors,omitempty"`
	Pulls        []LandedPull `json:"pulls,omitempty"`
	Evidence     []string     `json:"evidence,omitempty"`
}

// Who follows first parents so a later merge that also contains rev cannot
// take credit for it. Only a matching second parent verifies the landing.
func (t *Reader) Who(ctx context.Context, target, rev string) (*Attribution, error) {
	ref, _, err := t.sync(ctx, target)
	if err != nil {
		return nil, err
	}
	head, err := t.repo.commit(ref)
	if err != nil {
		return nil, err
	}
	sha, err := t.repo.commit(rev)
	if err != nil {
		return nil, err
	}
	msg, err := t.repo.git("show", "-s", "--format=%an%n%b", sha)
	if err != nil {
		return nil, err
	}
	author, body, _ := strings.Cut(msg, "\n")
	a := &Attribution{Commit: sha, Author: author, Makers: readMakers(said(body, agentTrailer), said(body, personTrailer)), State: "off-target"}
	first, err := t.repo.introduced(ctx, head, sha)
	if err != nil || first == "" {
		return a, err
	}
	a.State = "unrecorded"
	out, err := t.repo.git("show", "-s", "--format=%P%n%cI%n"+trailers(landedTrailer)+"%n%b", first)
	if err != nil {
		return nil, err
	}
	f := strings.SplitN(out, "\n", 4)
	if len(f) != 4 {
		return a, nil
	}
	parents := strings.Fields(f[0])
	l := &Landing{Commit: first}
	l.read(f[2])
	if len(parents) != 2 || parents[1] != string(l.Request) || l.Branch == "" {
		return a, nil
	}
	l.Time, err = time.Parse(time.RFC3339, f[1])
	if err != nil {
		return nil, fmt.Errorf("reading landing time: %w", err)
	}
	l.Title, _, _ = strings.Cut(f[3], "\n")
	a.Landing, a.State = l, "landed"
	m := readMakers(said(f[3], agentTrailer), said(f[3], personTrailer))
	a.Contributors = &m
	a.Pulls = readLandedPulls(said(f[3], pullTrailer))
	for _, proof := range parseTrailers(f[3]) {
		a.Evidence = append(a.Evidence, proof.check)
	}
	return a, nil
}

// Containment is monotone along the first-parent chain. Search from the
// oldest end for the first commit that includes sha, even inside a stack.
func (r Repo) introduced(ctx context.Context, head, sha string) (string, error) {
	ok, err := r.contains(head, sha)
	if err != nil || !ok {
		return "", err
	}
	if sha == head {
		return head, nil
	}
	raw, err := r.git("rev-list", "--first-parent", head)
	if err != nil {
		return "", err
	}
	ids := strings.Fields(raw)
	lo, hi := 0, len(ids)
	for lo+1 < hi {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		mid := (lo + hi) / 2
		yes, err := r.contains(ids[mid], sha)
		if err != nil {
			return "", err
		}
		if yes {
			lo = mid
		} else {
			hi = mid
		}
	}
	return ids[lo], nil
}
