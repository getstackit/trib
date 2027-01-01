package engine

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

// Branch is work that nobody has handed over yet.
type Branch struct {
	Name   string    `json:"name"`
	SHA    string    `json:"sha"`
	Title  string    `json:"title"` // what it was announced as, or else its newest commit
	Author string    `json:"author"`
	Time   time.Time `json:"time"` // of its newest commit
	// Started is when it was announced, if it was.
	Started *time.Time `json:"started,omitempty"`
	// State is active, quiet or dormant, depending on how long ago its newest commit is.
	State    string `json:"state"`
	Commits  int    `json:"commits"`            // how many it would land, if it isn't squashed
	OnSource string `json:"onSource,omitempty"` // git or the adapter that supplied On
	On       string `json:"on,omitempty"`       // the branch it is stacked on, if that hasn't landed either
	Pull     *Pull  `json:"pull,omitempty"`
	// Next says what an approved pull request still needs to get into the queue.
	Next   string `json:"next,omitempty"`
	Hotfix string `json:"hotfix,omitempty"` // the stage that it is a hotfix for, if trib hotfix made it
	Makers
	Extent
}

// Extent is how much a piece of work changes and what is known about that. It leaves out
// what only the work below it changes.
type Extent struct {
	// Folders are the parts of the repository that it changes files in, see layout, and "."
	// for files at the top.
	Folders []string `json:"folders,omitempty"`
	Lines   int      `json:"lines,omitempty"` // added and taken out, commit by commit
	// Passed has the checks it needs to land that passed for its newest files. That counts
	// what is below it, but not what landed since it was begun.
	Passed []string `json:"passed,omitempty"`
	// Evidence maps each matching check to the commit that recorded it.
	// Unproven lists the remaining first-stage checks when we examined the tip.
	FromRequest []string          `json:"fromRequest,omitempty"`
	Evidence    map[string]string `json:"evidence,omitempty"`
	Unproven    []string          `json:"unproven,omitempty"`
}

const (
	// showBranches is the most branches a snapshot has. More than that can't be told
	// apart on the page.
	showBranches = 500
	// quietBranch is when it becomes worth saying that nothing has happened for a while.
	quietBranch = 2 * time.Hour
	// dormantBranch is when a branch stops getting a line of its own.
	dormantBranch = 24 * time.Hour
	// staleBranch is when a branch that nobody touches stops being work in progress.
	staleBranch = 14 * 24 * time.Hour
)

func branchState(newest time.Time) string {
	switch age := time.Since(newest); {
	case age < quietBranch:
		return "active"
	case age < dormantBranch:
		return "quiet"
	default:
		return "dormant"
	}
}

// tip is the newest commit of a branch on the remote.
type tip struct {
	sha, branch          string
	of                   string // the branch it was on, if that went on since
	time                 time.Time
	author, email, title string
	notice               *announcement
}

// The same log walk that finds the unlanded commits also tells us which
// branch tips are unmerged. Read the refs once, including aliases, and
// pass each distinct commit to Git once, in readWork order.
func (r Repo) scanBranches(target, head string) (queueScan, error) {
	if isID(head) && !isHotfixBranch(target) {
		if refs, ok := r.refList(protocol.Branches); ok && strings.Count(refs, "\n") <= 64 {
			if scan, ok := r.branchWork(target, head, refs); ok {
				return scan, nil
			}
		}
	}
	tips, err := r.tips(head)
	return queueScan{tips: tips}, err
}

func (r Repo) branchWork(target, head, refs string) (queueScan, bool) {
	var scan queueScan
	for line := range strings.Lines(refs) {
		id, ref, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		name := strings.TrimPrefix(ref, protocol.Branches)
		if id == head || strings.HasPrefix(name, protocol.RequestBranches) {
			continue
		}
		if name == target {
			return queueScan{}, false // the caller is comparing with a different base
		}
		scan.tips = append(scan.tips, tip{sha: id, branch: name})
	}
	if err := scan.readWork(r, target, head); err != nil {
		return queueScan{}, false
	}
	scan.tips = slices.DeleteFunc(scan.tips, func(t tip) bool {
		_, found := scan.commits[t.sha]
		return !found
	})
	for i := range scan.tips {
		t := &scan.tips[i]
		c := scan.commits[t.sha]
		t.author, t.email, t.title, t.time = c.author, c.email, c.title, c.committed
	}
	// refList already broke ties by ref name.
	slices.SortStableFunc(scan.tips, func(a, b tip) int { return a.time.Compare(b.time) })
	return scan, true
}

// tips lists the branches with something that head doesn't have, oldest first.
func (r Repo) tips(head string) ([]tip, error) {
	out, err := r.git("for-each-ref", "--no-merged="+head, "--sort=refname", "--sort=committerdate",
		"--format=%(objectname)%00%(refname)%00%(committerdate:iso-strict)%00%(authorname)%00%(authoremail:trim)%00%(contents:subject)", protocol.Branches)
	if err != nil {
		return nil, err
	}
	var found []tip
	for line := range strings.Lines(out) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), "\x00", 6)
		if len(f) != 6 {
			return nil, fmt.Errorf("unexpected output from git for-each-ref: %q", line)
		}
		if strings.HasPrefix(f[1], protocol.Branches+protocol.RequestBranches) {
			continue
		}
		when, err := time.Parse(time.RFC3339, f[2])
		if err != nil {
			return nil, err
		}
		found = append(found, tip{sha: f[0], branch: strings.TrimPrefix(f[1], protocol.Branches), time: when,
			author: f[3], email: f[4], title: f[5]})
	}
	return found, nil
}

// pendingBranches lists the work that isn't on head and wasn't handed over, newest first. It
// leaves out branches that were given up or look forgotten. Those that keep says yes to
// are active however old they are, unless it is nil.
func (u *unlanded) pendingBranches(keep func(branch string) bool) []Branch {
	tips := slices.Clone(u.branchTips)
	slices.SortStableFunc(tips, func(a, b tip) int { return cmp.Or(b.time.Compare(a.time), cmp.Compare(a.branch, b.branch)) })
	var found []Branch
	for _, tip := range tips {
		if len(found) == showBranches {
			break
		}
		name, state := tip.branch, branchState(tip.time)
		if tip.of != "" || isHotfixBranch(name) {
			continue
		}
		if keep != nil && keep(name) {
			state = "active"
		} else if time.Since(tip.time) > staleBranch {
			continue
		}
		if u.asks[tip.sha] != "" || u.commits[tip.sha].drops != "" || slices.ContainsFunc(found, func(b Branch) bool { return b.SHA == tip.sha }) {
			continue
		}
		b := Branch{SHA: tip.sha, Name: name, Time: tip.time, Author: tip.author, Title: tip.title, State: state}
		if a := tip.notice; a != nil && a.title != "" {
			b.Title, b.Started, b.Makers, b.Hotfix = a.title, &a.began, a.by, a.hotfix
		}
		found = append(found, b)
	}
	for i := range found {
		b := &found[i]
		own := u.own(b.SHA, "")
		for _, c := range own {
			if !c.says() {
				b.Commits++
			}
			// Others may build on a hotfix that has landed, or merge it.
			if b.Hotfix == "" && c.mends != "" && !u.reach(u.tips[hotfixBranch(c.mends)])[c.sha] {
				b.Hotfix = c.mends
			}
		}
		if last, began := announced(own, b.Name); last != nil && b.Started == nil {
			b.Title, b.Started = last.title, &began
		}
	}
	return found
}

const extentFormat = "--format=%x01%H%x02%(trailers:key=" + trailerName + ",separator=%x0A)%x02"

// extentLog returns cached records and any fresh batch separately so a
// refresh need not copy the entire log under the answer cache lock.
// The queue scan has already selected the commits. Read stats for just
// the misses, in one call, and keep a commit's diff and evidence together
// as other branches join or leave the queue. Scope reuse to one target
// and repository config. Large queues still fit on stdin via log.
func (r Repo) extentLog(head string, u *unlanded) ([]string, error) {
	config, ok := r.shared("config")
	if !ok || !isID(head) || len(u.work) >= 1000 || !r.plainHistory() {
		stats, err := r.log(head, slices.Sorted(maps.Values(u.tips)), "-z", "--numstat", extentFormat)
		return []string{stats}, err
	}
	prefix := "extent\x00" + head + "\x00" + config + "\x00"
	a := r.answers()
	out := make([]string, 0, len(u.work))
	var missing []string
	a.mu.Lock()
	for _, c := range u.work {
		if cached, ok := a.known[prefix+c.sha]; ok {
			out = append(out, cached.out)
		} else {
			missing = append(missing, c.sha)
		}
	}
	a.mu.Unlock()
	if len(missing) == 0 {
		return out, nil
	}
	args := []string{"log", "--no-walk=unsorted", "-z", "--numstat", extentFormat}
	stats, err := r.run(append(args, missing...)...)
	if err != nil {
		return nil, err
	}
	// Only split a complete response, with one record per requested
	// commit. A path or trailer may itself contain the separator.
	entries := strings.Split(strings.TrimPrefix(stats, "\x01"), "\x01")
	if now, ok := r.shared("config"); ok && now == config && len(entries) == len(missing) && r.plainHistory() {
		for i, entry := range entries {
			if strings.HasPrefix(entry, missing[i]+"\x02") {
				a.remember(prefix+missing[i], answer{out: "\x01" + entry})
			}
		}
	}
	return append(out, stats), nil
}

// appendStats reads the NUL-delimited --numstat rows for one commit.
func appendStats(files []string, stats string) ([]string, int) {
	start, lines := len(files), 0
	stats = strings.TrimLeft(stats, "\x00\n")
	for stats != "" {
		var row string
		row, stats, _ = strings.Cut(stats, "\x00")
		add, rest, _ := strings.Cut(row, "\t")
		del, file, ok := strings.Cut(rest, "\t")
		if !ok {
			continue
		}
		if file == "" { // A rename gives the old and new names in separate fields.
			_, stats, _ = strings.Cut(stats, "\x00")
			file, stats, _ = strings.Cut(stats, "\x00")
		}
		added, _ := strconv.Atoi(add) // "-" for a binary file
		cut, _ := strconv.Atoi(del)
		lines += added + cut
		// One path per directory run is enough to find its part. Keep
		// every project file, since it can change the layout for other commits.
		if len(files) == start || folderIn(file) != folderIn(files[len(files)-1]) || isProjectFile(file) {
			files = append(files, file)
		}
	}
	return files, lines
}

// extents fills in the extent of the work in a queue. Checks are those of the first stage.
func (t *Trib) extents(head string, config *Config, q *Queue) error {
	u := q.unlanded
	if len(u.work) == 0 {
		return nil
	}
	out, err := t.repo.extentLog(head, u)
	if err != nil {
		return err
	}
	type change struct {
		files  []string
		lines  int
		proves []evidence
	}
	changes := make(map[string]change, len(u.work))
	var touched []string
	for _, batch := range out {
		for entry := range strings.SplitSeq(batch, "\x01") {
			sha, rest, _ := strings.Cut(entry, "\x02")
			trailers, stats, ok := strings.Cut(rest, "\x02")
			if !ok {
				continue
			}
			start := len(touched)
			var lines int
			touched, lines = appendStats(touched, stats)
			changes[sha] = change{files: touched[start:], lines: lines, proves: parseTrailers(trailers)}
		}
	}
	parts, err := t.repo.layout(head, touched)
	if err != nil {
		return err
	}
	landed, _, err := t.evidence(head)
	if err != nil {
		return err
	}
	of := func(tip, on string, work ...Request) (e Extent, err error) {
		var below map[string]bool
		if on != "" {
			below = u.reach(u.tips[on])
		}
		found := passes{}
		for commit := range u.orderedWork(tip, nil) {
			c := changes[commit.sha]
			// A branch inherits evidence from below. Prefer the first recording
			// in topological order when the same evidence appears more than once.
			for _, p := range c.proves {
				found.add(p, commit.sha)
			}
			if !below[commit.sha] {
				for _, file := range c.files {
					e.Folders = append(e.Folders, parts.folder(file))
				}
				e.Lines += c.lines
			}
		}
		slices.Sort(e.Folders)
		e.Folders = slices.Compact(e.Folders)
		if len(e.Folders) == 0 {
			return e, nil
		}
		if len(found) == 0 && len(landed) == 0 && (len(work) == 0 || len(work[0].proofs) == 0) {
			e.Unproven = config.Stages[0].Checks
			return e, nil
		}
		// Prefer the branch's own passes. Look up only the keys it needs
		// in the shared history, even when its own pass no longer counts.
		checks, err := t.planChecks(config, config.Stages[0], tip, found, landed)
		for _, c := range checks {
			t.requestProof(&c, work)
			if c.carried != "" {
				e.FromRequest = append(e.FromRequest, c.name)
			}
			if c.evidence != "" {
				e.Passed = append(e.Passed, c.name)
				if e.Evidence == nil {
					e.Evidence = map[string]string{}
				}
				e.Evidence[c.name] = c.evidence
			} else {
				e.Unproven = append(e.Unproven, c.name)
			}
		}
		return e, err
	}
	for i := range q.Branches {
		b := &q.Branches[i]
		if b.Extent, err = of(b.SHA, b.On); err != nil {
			return err
		}
	}
	for i := range q.Requests {
		r := &q.Requests[i]
		if r.Extent, err = of(r.SHA, r.On, *r); err != nil {
			return err
		}
	}
	return nil
}

// on returns the unlanded branch that another builds on. What a project's own tool
// says about a branch counts for more than its commits.
func (u *unlanded) on(branch string, s *Stacks) (string, string) {
	on := u.nearest(branch, false)
	if on != "" && u.of[on] == u.branchOf(branch) {
		return on, "git" // no tool knows about that
	}
	if s != nil {
		if on, ok := s.On[u.branchOf(branch)]; ok {
			if _, ok := u.tips[on]; !ok {
				return "", ""
			}
			return on, s.From
		}
	}
	if on != "" {
		return on, "git"
	}
	return "", ""
}

// Index both the physical tips and the work underneath announcements once
// per queue scan. Which requests can hold up a branch may still change.
func (u *unlanded) indexBranches() {
	u.byCommit = make(map[string][]string, len(u.tips))
	names := slices.DeleteFunc(slices.Sorted(maps.Keys(u.tips)), isHotfixBranch)
	for _, name := range names {
		if done := u.finished(name); done != u.tips[name] {
			u.byCommit[done] = append(u.byCommit[done], name)
		}
	}
	for _, name := range names {
		tip := u.tips[name]
		u.byCommit[tip] = append(u.byCommit[tip], name)
	}
}

// nearest finds the closest branch by ancestry, optionally only among submissions.
func (u *unlanded) nearest(branch string, submitted bool) string {
	own, done := u.branchOf(branch), u.finished(branch)
	// The first branch on the way down is the nearest.
	seen, next := map[string]bool{}, []string{u.tips[branch]}
	for len(next) > 0 {
		commit := next[0]
		next = next[1:]
		// Real tips precede announcements. Among equal candidates the
		// lexicographically last name wins, as in the old sorted scan.
		for _, name := range slices.Backward(u.byCommit[commit]) {
			tip := u.tips[name]
			if tip == u.tips[branch] || (tip != commit && commit == done) {
				continue
			}
			if submitted && (u.asks[tip] == "" || u.passed[name] && u.of[name] == own) {
				continue
			}
			return name
		}
		for _, p := range u.parents[commit] {
			if _, ok := u.parents[p]; ok && !seen[p] {
				seen[p] = true
				next = append(next, p)
			}
		}
	}
	return ""
}
