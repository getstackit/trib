package engine

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

const (
	mostCode = 1 << 20 // how much of a diff the page gets
	mostFile = 1 << 20 // and how long a file can be that it gets whole
)

// Code is what a commit, a piece of work or a release changes in the files.
type Code struct {
	Approval *CodeApproval `json:"approval,omitempty"`
	From     string        `json:"from"` // empty for the first commit of all
	To       string        `json:"to"`
	Title    string        `json:"title"`
	Author   string        `json:"author"`
	Time     time.Time     `json:"time"`
	Branch   string        `json:"branch,omitempty"` // if it is about the work on one
	Range    bool          `json:"range,omitempty"`  // if somebody asked for both ends
	Diff     string        `json:"diff"`
	Cut      bool          `json:"cut,omitempty"` // there is more than fits here
}

// CodeApproval identifies the hold on the submitted tip shown in the drawer.
type CodeApproval struct {
	Reason string   `json:"reason"`
	Files  []string `json:"files,omitempty"`
}

func (q *Queue) codeApproval(c *Code) *CodeApproval {
	if q == nil {
		return nil
	}
	for _, r := range q.Requests {
		if r.SHA != c.To || c.Branch != "" && r.Branch != c.Branch || r.State != QueueStateHeld ||
			(r.Reason != ReasonNeedsApproval && r.Reason != ReasonNeedsPull) {
			continue
		}
		if r.Risk != nil && r.Risk.Approval != "" {
			return &CodeApproval{Reason: r.Risk.Approval, Files: r.Risk.ApprovalFiles}
		}
		if r.Pull != nil && r.Pull.Number == r.AboutPull {
			return &CodeApproval{Reason: "Pull request #" + strconv.Itoa(r.Pull.Number) + " needs approval"}
		}
		return &CodeApproval{Reason: r.Why}
	}
	return nil
}

// Code returns the changes of what a name stands for: those of a commit, by its hash or the
// start of that, those between two commits as "a..b", or the work on a branch that isn't on
// the target yet. With "a..b" for two branches, it is the work on b that isn't on a.
func (t *Reader) Code(ctx context.Context, target, name string) (*Code, error) {
	return t.CodeInQueue(ctx, target, name, nil)
}

// CodeInQueue puts files waiting for review ahead of the size limit.
func (t *Reader) CodeInQueue(ctx context.Context, target, name string, queue *Queue) (*Code, error) {
	ref := t.Here(target)
	c := &Code{}
	var err error
	if from, to, both := strings.Cut(name, ".."); both {
		if isHash(from) || isHash(to) {
			c.Range = true
			if c.From, err = t.codeCommit(ref, from); err == nil {
				c.To, err = t.codeCommit(ref, to)
			}
		} else if a, b := t.codeTip(from), t.codeTip(to); a != "" && b != "" {
			c.Branch, c.To = to, b
			c.From, err = t.repo.git("merge-base", a, b)
		} else {
			err = errors.New("one of those branches isn't there any more")
		}
	} else if c.To, err = t.codeCommit(ref, name); err == nil {
		// What landed as a merge counts from what was there before.
		parents, err := t.repo.git("rev-list", "--parents", "-n", "1", c.To)
		if err != nil {
			return nil, err
		}
		if all := strings.Fields(parents); len(all) > 1 {
			c.From = all[1]
		}
	} else if tip := t.codeTip(name); tip != "" {
		c.Branch, c.To = name, tip
		c.From, err = t.repo.git("merge-base", ref, tip)
	}
	if err != nil {
		return nil, err
	}
	about, err := t.repo.git("show", "-s", "--format=%s%x00%an%x00%cI", c.To)
	if err != nil {
		return nil, err
	}
	if of := strings.Split(strings.TrimSpace(about), "\x00"); len(of) == 3 {
		c.Title, c.Author = of[0], of[1]
		c.Time, _ = time.Parse(time.RFC3339, of[2]) // git wrote it
	}
	from := c.From
	if from == "" {
		if from, err = t.repo.git("hash-object", "-t", "tree", "/dev/null"); err != nil {
			return nil, err
		}
	}
	// A person's settings could change what a diff looks like, and the page has to read it.
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--find-renames", "--submodule=short",
		"--src-prefix=a/", "--dst-prefix=b/", "--unified=3"}
	c.Approval = queue.codeApproval(c)
	order := c.Approval != nil && len(c.Approval.Files) > 0
	if order {
		args = append(args, "--raw", "-z", "--patch")
	}
	out, err := t.repo.commands().Run(ctx, append(args, from, c.To)...)
	if order {
		out = approvalFirst(out, c.Approval.Files)
	}
	c.Diff, c.Cut = cutDiff(out, mostCode)
	return c, err
}

// Git emits raw records and patches in the same order. Use the NUL-delimited
// paths so spaces, quoting and either side of a rename work without parsing headers.
func approvalFirst(out string, paths []string) string {
	raw, patch, ok := strings.Cut(out, "\x00\x00")
	if !ok {
		return out
	}
	pending := make(map[string]bool, len(paths))
	for _, path := range paths {
		pending[path] = true
	}
	var first, rest strings.Builder
	tail := patch
	for raw != "" {
		var header, path string
		header, raw, _ = strings.Cut(raw, "\x00")
		path, raw, _ = strings.Cut(raw, "\x00")
		needs := pending[path]
		if strings.ContainsAny(header, "RC") {
			path, raw, _ = strings.Cut(raw, "\x00")
			needs = needs || pending[path]
		}
		end := len(tail)
		if i := strings.Index(tail, "\ndiff --git "); i >= 0 {
			end = i + 1
		}
		if end == 0 {
			return patch
		}
		dest := &rest
		if needs {
			dest = &first
		}
		dest.WriteString(tail[:end])
		if tail[end-1] != '\n' {
			dest.WriteByte('\n')
		}
		tail = tail[end:]
	}
	if tail != "" {
		return patch
	}
	return first.String() + rest.String()
}

// cutDiff leaves out the files at the end of a diff that is too long. If that would be all of
// them, it leaves out the end of the first.
func cutDiff(diff string, most int) (string, bool) {
	if len(diff) <= most {
		return diff, false
	}
	short := diff[:most]
	for _, start := range []string{"\ndiff --git ", "\n@@ "} {
		if i := strings.LastIndex(short, start); i > 0 {
			return short[:i+1], true
		}
	}
	return "", true
}

func isHash(name string) bool {
	const shortest = 7
	return len(name) >= shortest && strings.Trim(name, "0123456789abcdef") == ""
}

// codeTip returns the newest commit of a branch, or nothing if there is no such branch.
func (t *Reader) codeTip(name string) string {
	if name == "@" || strings.ContainsAny(name, "^~:") || strings.Contains(name, "@{") {
		return "" // git would take more than the name of a branch
	}
	tip, err := t.repo.commit(t.Here(name))
	if err != nil {
		return ""
	}
	return tip
}

// codeCommit finds the commit that a hash or the start of one stands for, if the page may show it.
func (t *Reader) codeCommit(ref, hash string) (string, error) {
	if !isHash(hash) {
		return "", errors.New("there is no branch or commit with that name any more")
	}
	commit, err := t.repo.commit(hash)
	if err != nil {
		return "", errors.New("there is no commit " + hash + " here")
	}
	return commit, t.mayShow(ref, commit)
}

// mayShow says no to what is in this clone and on no branch, such as a commit that somebody
// took back. An environment can have run one whose branch is gone.
func (t *Reader) mayShow(ref, commit string) error {
	if on, err := t.repo.contains(ref, commit); err != nil || on {
		return err
	}
	if fix, err := t.repo.isHotfix(commit); err != nil || fix {
		return err
	}
	out, err := t.repo.git("for-each-ref", "--count=1", "--contains", commit, "--format=x", branchesUnder(t.Here("x")))
	if err != nil || strings.TrimSpace(out) != "" {
		return err
	}
	if was, err := t.released(ref, commit); err != nil || was {
		return err
	}
	return errors.New("that commit isn't on any branch")
}

// branchesUnder returns where a branch called x is, without its name.
func branchesUnder(ref string) string {
	if under, ok := strings.CutSuffix(ref, "/x"); ok && strings.HasPrefix(ref, "refs/") {
		return under
	}
	return "refs/heads"
}

// CodeFile returns a file as it is in a commit, for people who want to see what is around a change.
func (t *Reader) CodeFile(ctx context.Context, target, commit, path string) (string, error) {
	if !isID(commit) {
		return "", errors.New("a file needs a full commit hash")
	}
	if err := t.mayShow(t.Here(target), commit); err != nil {
		return "", err
	}
	size, err := t.repo.git("cat-file", "-s", commit+":"+path)
	if err != nil {
		return "", errors.New("there is no " + path + " in that commit")
	}
	if n, err := strconv.Atoi(strings.TrimSpace(size)); err != nil || n > mostFile {
		return "", errors.New(path + " is too long to show here")
	}
	return t.repo.commands().Blob(ctx, commit+":"+path)
}
