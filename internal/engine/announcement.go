package engine

import (
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

const beganTrailer = "Trib-Began"

// An announcement is an empty commit beside the branch. Its parent is the
// tip when it was made. A later push revives dropped work with its old title.
type announcement struct {
	scope                                string
	id, head, ref, title, author, hotfix string
	when, began                          time.Time
	by                                   Makers
	dropped                              bool
}

func (r Repo) announcements(branch string) (map[string]*announcement, error) {
	const fallback = protocol.Branches + protocol.AnnouncementBranches
	refs := []string{protocol.Announcements + branch, fallback + branch}
	if list, err := r.listRefs(refs...); err != nil || list == "" {
		return nil, err
	}
	records, err := r.gitMarkers("--sort=committerdate", refs...)
	if err != nil {
		return nil, err
	}
	all := map[string]*announcement{}
	for _, rec := range records {
		name, shared := strings.CutPrefix(rec.ref, protocol.Announcements)
		ref := rec.ref
		if !shared {
			name = strings.TrimPrefix(rec.ref, fallback)
			ref = "refs/heads/" + protocol.AnnouncementBranches + name
		}
		dropped := slices.Contains(said(rec.body, dropTrailer), name)
		if !dropped && !slices.Contains(said(rec.body, startTrailer), name) {
			continue
		}
		a := &announcement{scope: readScope(rec.body), id: rec.id, head: rec.parent, ref: ref, title: rec.title, author: rec.author, when: rec.when, began: rec.when, dropped: dropped,
			by: rec.makers()}
		if values := said(rec.body, beganTrailer); len(values) > 0 {
			if began, err := time.Parse(time.RFC3339, values[0]); err == nil {
				a.began = began
			}
		} else if dropped {
			a.title = ""
		}
		if values := said(rec.body, hotfixForTrailer); len(values) > 0 {
			a.hotfix = values[0]
		}
		all[name] = a
	}
	return all, nil
}

// Overlay announcements only for status and events, after matching requests
// against real branch tips. Never use these commits to decide what lands.
func (scan *queueScan) showAnnouncements(r Repo) error {
	all, err := r.announcements("")
	if err != nil || len(all) == 0 {
		return err
	}
	indices := map[string]int{}
	for i, t := range scan.tips {
		if t.of == "" {
			indices[t.branch] = i
		}
	}
	for branch, a := range all {
		i, found := indices[branch]
		if found && scan.tips[i].sha != a.head {
			if ok, err := r.contains(scan.tips[i].sha, a.head); err != nil {
				return err
			} else if ok {
				scan.tips[i].notice = a
			}
			continue
		}
		if !found {
			// The branch may have no unmerged commits yet, or have been deleted.
			if id, err := r.ref(protocol.Branches + branch); err != nil {
				return err
			} else if id != a.head {
				continue
			}
		}
		if slices.ContainsFunc(scan.requests, func(q Request) bool { return q.Branch == branch && q.SHA == a.head }) {
			continue
		}
		t := tip{sha: a.id, branch: branch, author: a.author, time: a.when, title: a.title, notice: a}
		if found {
			scan.tips[i] = t
		} else {
			scan.tips = append(scan.tips, t)
		}
		// includeEarlier may already have walked the physical tips.
		scan.work, scan.commits = nil, nil
	}
	return nil
}
