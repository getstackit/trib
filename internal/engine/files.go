package engine

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/git"
)

// input is what a check gets to see of a commit.
type input struct {
	commit  string // to check out
	tree    string // its files, which evidence is about
	preview bool   // only the tree ID is known, Git may not have the object
	only    bool   // whether they are only those that the check declares
	note    string // why they aren't, if it declares some
	needs   string // stands for the steps that the check needs, if any
}

func (in input) key(c plannedCheck) EvidenceKey { return evidenceKey(in.tree, c.Command()+in.needs) }

// inputTTL is how long inputs are remembered. Nothing refers to the commits they are
// in, so git deletes those after some weeks.
const inputTTL = time.Hour

// Planning and status only need the tree to compare evidence.
func (t *Reader) input(c plannedCheck, commit string) (input, error) {
	return t.checkInput(c, commit, false)
}

func (t *Reader) checkInput(c plannedCheck, commit string, checkout bool) (in input, err error) {
	if in, err = t.filesFor(c, commit, checkout); err == nil && len(c.Needs) > 0 {
		in.needs, err = t.needsKey(c, commit)
	}
	return in, err
}

// Checks and their prerequisite steps often ask for the same commit. Resolve
// names afresh and let the next batch see any changes to Git replacements.
func (t *Reader) inputTree(commit string) (string, error) {
	if t.trees == nil || !isID(commit) {
		return t.repo.tree(commit)
	}
	if tree, ok := t.trees[commit]; ok {
		return tree, nil
	}
	tree, err := t.repo.tree(commit)
	if err == nil {
		t.trees[commit] = tree
	}
	return tree, err
}

func (t *Reader) filesFor(c plannedCheck, commit string, checkout bool) (input, error) {
	tree, err := t.inputTree(commit)
	if err != nil || len(c.Files) == 0 || c.all {
		return input{commit: commit, tree: tree}, err
	}
	t.inputs.mu.Lock()
	defer t.inputs.mu.Unlock()
	if time.Since(t.inputs.since) > inputTTL {
		t.inputs.known, t.inputs.since = map[string]input{}, time.Now()
		t.inputs.subsets = subsetCache{}
		t.inputs.checkouts = map[string]string{}
	}
	always := c.Always()
	// A map lookup can borrow the key bytes. Only a miss needs a durable string.
	var buf [1024]byte
	id := appendSelectionKey(buf[:0], tree, c.Files, always)
	in, ok := t.inputs.known[string(id)]
	// A snapshot only compares evidence. A subsequent checkout or diff
	// must first put the selected tree in Git, even on a cache hit.
	preview := t.repo.view != nil && !checkout
	if !ok || in.preview && !preview {
		if preview && t.matches != nil && t.matches.queue != nil && (len(always) != 0 || !literalPaths(c.Files)) {
			t.matches.prepare(t.repo, tree, c.Files, always, t.inputs.known)
		}
		selection := fileSelection{matches: t.matches, cache: t.inputs.subsets, indexes: t.indexes, preview: preview}
		subset, unmatched, err := t.repo.only(tree, c.Files, always, selection)
		if err != nil {
			return input{}, err
		}
		if unmatched != "" {
			// A typo must never hide files from a check.
			in = input{tree: tree, note: fmt.Sprintf("%s in its files, so it got all of them", unmatched)}
		} else {
			in = input{tree: subset, only: true, preview: preview}
		}
		t.inputs.known[string(id)] = in
	}
	if !in.only {
		in.commit = commit // several commits can have the same tree
	} else if checkout {
		// Different candidates can expose exactly the same files. Give them
		// the same parentless checkout even when prepared at different times.
		in.commit = t.inputs.checkouts[in.tree]
		if in.commit == "" {
			in.commit, err = t.repo.commitTree(context.Background(), "trib: only the files that a check declares\n", in.tree)
			if err != nil {
				return input{}, err
			}
			t.inputs.checkouts[in.tree] = in.commit
		}
	}
	return in, nil
}

// jobFor keeps clean and incremental runs on the same check and worker lane.
func (c plannedCheck) jobFor(commit string) CheckJob {
	return CheckJob{Check: CheckName(c.name), Command: c.Script(), Commit: commit, Env: c.Env, Packs: c.Packs, NoDepot: c.DepotOff() || len(c.Needs) > 0, Secrets: c.Secrets, Kind: StageName(c.kind), Rank: c.rank, Tests: c.Tests, Began: c.began, RunsOn: c.RunsOn}
}

// job prepares a check to run on a commit, with what it needs. That can take a step.
func (t *Trib) job(ctx context.Context, c plannedCheck, commit string) (CheckJob, error) {
	in, err := t.checkInput(c, commit, true)
	job := c.jobFor(in.commit)
	job.Beside, job.Aside, job.Hurry = c.beside, c.turn != nil, c.turn
	job.Limit, job.Muted = t.limits.of(c), t.mutedOf(c)
	if in.only {
		job.Files = c.Files
	}
	if err == nil {
		job.Command, err = t.commandWith(ctx, c, commit)
	}
	return job, err
}

// pathspecs turns patterns into what git calls them.
func pathspecs(patterns []string) (specs []string) {
	for _, p := range patterns {
		if left, ok := strings.CutPrefix(p, "!"); ok {
			specs = append(specs, ":(top,exclude,glob)"+left)
		} else {
			specs = append(specs, ":(top,glob)"+p)
		}
	}
	return specs
}

type fileSelection struct {
	matches *pathMatches
	cache   subsetCache
	indexes fileIndexes
	preview bool
}

// only makes a tree with only those files of another one that match the patterns, or
// says what is wrong with the patterns. What git needs to treat the files the same way
// comes along: the .gitignore and .gitattributes in the directories that lead to them. So
// do the files that match always, which may be none.
func (r Repo) only(tree string, patterns, always []string, selection fileSelection) (subset, unmatched string, err error) {
	literal := len(always) == 0 && literalPaths(patterns)
	// A glob earlier in the same plan may already have listed this
	// entire tree. Reuse its modes and IDs for literal previews too.
	if index := selection.indexes[tree]; literal && selection.preview && index != nil {
		if id, ok := index.literalTreeID(patterns, len(tree)); ok {
			return id, "", nil
		}
	}
	paths := patterns
	if !literal && len(always) == 0 {
		paths = r.recursivePaths(tree, patterns)
	}
	if len(always) == 0 && len(paths) > 0 {
		if subset, ok, err := r.nativeSubset(tree, paths, selection.cache); ok {
			return subset, "", err
		}
	}
	return r.selectFiles(tree, patterns, always, literal, selection)
}

// Keep a source index read-only while several checks select different
// paths from it. Each subset is written to a separate, empty index.
type fileIndex struct {
	sourceReady bool
	matches     map[string][]bool
	dir         string
	all         []string
	always      []string
	more        string
}

type fileIndexes map[string]*fileIndex

func (indexes fileIndexes) close() {
	for _, index := range indexes {
		index.close()
	}
}

func (index *fileIndex) close() {
	if index.dir != "" {
		os.RemoveAll(index.dir)
	}
}

func (r Repo) selectFiles(tree string, patterns, always []string, literal bool, selection fileSelection) (subset, unmatched string, err error) {
	indexes := selection.indexes
	index := indexes[tree]
	if index == nil {
		index = &fileIndex{}
		// Bound the number of complete listings retained for a large batch.
		if literal || indexes == nil || len(indexes) >= 4 {
			defer index.close()
		} else {
			indexes[tree] = index
		}
	}
	run := func(name string) func(string, ...string) (string, error) {
		return func(input string, args ...string) (string, error) {
			if index.dir == "" {
				dir, err := os.MkdirTemp("", "trib-index-")
				if err != nil {
					return "", err
				}
				index.dir = dir
			}
			env := []string{"GIT_INDEX_FILE=" + filepath.Join(index.dir, name)}
			return r.commands().RunEnv(context.Background(), env, input, args...)
		}
	}
	write := func(entries string) (string, string, error) {
		// update-index adds to an existing index. Never inherit a previous subset.
		if index.dir != "" {
			if err := os.Remove(filepath.Join(index.dir, "subset")); err != nil && !os.IsNotExist(err) {
				return "", "", err
			}
		}
		return selection.cache.writeSubset(run("subset"), entries)
	}
	if literal {
		entries, why, err := r.literalEntries(tree, patterns)
		if err != nil || why != "" {
			return "", why, err
		}
		return write(entries)
	}
	runSource := run("source")
	source := func(input string, args ...string) (string, error) {
		if !index.sourceReady {
			if _, err := runSource("", "read-tree", tree); err != nil {
				return "", err
			}
			index.sourceReady = true
		}
		return runSource(input, args...)
	}
	if index.all == nil {
		var all string
		var found bool
		if selection.preview && selection.matches != nil {
			all, found = selection.matches.staged[tree]
			if found && !r.plainHistory() {
				found = false
			}
		}
		if !found {
			var err error
			all, err = source("", "ls-files", "-z", "--stage")
			if err != nil {
				return "", "", err
			}
		}
		index.all = strings.Split(strings.TrimSuffix(all, "\x00"), "\x00")
		if selection.preview && selection.matches != nil {
			index.matches = selection.matches.forListing(index.all, len(tree))
		}
	}
	entries, why, err := index.selectedEntries(source, patterns, always, selection.matches)
	if err != nil || why != "" {
		return "", why, err
	}
	if selection.preview {
		if id, ok := git.IndexTreeID(entries, len(tree)); ok {
			return id, "", nil
		}
	}
	return write(entries)
}

func (index *fileIndex) selectedEntries(source func(string, ...string) (string, error), patterns, always []string, matches *pathMatches) (string, string, error) {
	var buf [1024]byte
	var key []byte
	if index.matches != nil {
		key = appendSelectionKey(buf[:0], "", patterns, always)
		if keep := index.matches[string(key)]; keep != nil {
			return index.rows(keep), "", nil
		}
	}
	keep, unchecked := index.simpleMatches(patterns)
	if keep == nil {
		list := []string{"ls-files", "-z", "--error-unmatch", "--"}
		matched, err := source("", append(slices.Clone(list), pathspecs(patterns)...)...)
		if exitCode(err) == 1 {
			for _, p := range unchecked {
				if strings.HasPrefix(p, "!") {
					continue
				}
				if _, err := source("", append(slices.Clone(list), ":(top,glob)"+p)...); exitCode(err) == 1 {
					return "", fmt.Sprintf("nothing matches %q", p), nil
				}
			}
		}
		if exitCode(err) == 1 || err == nil && matched == "" {
			return "", "nothing is left", nil
		} else if err != nil {
			return "", "", err
		}
		keep = make([]bool, len(index.all))
		if err := index.mark(keep, matched); err != nil {
			return "", "", err
		}
	}
	if len(always) > 0 {
		if !slices.Equal(always, index.always) {
			more, err := source("", append([]string{"ls-files", "-z", "--"}, pathspecs(always)...)...)
			if err != nil {
				return "", "", err
			}
			index.always, index.more = slices.Clone(always), more
		}
		if err := index.mark(keep, index.more); err != nil {
			return "", "", err
		}
	}
	index.includeMetadata(keep)
	if index.matches != nil && matches.reserve(len(key)+len(keep)+64) {
		index.matches[string(key)] = keep
	}
	return index.rows(keep), "", nil
}

func (index *fileIndex) literalTreeID(patterns []string, width int) (string, bool) {
	keep, _ := index.simpleMatches(patterns)
	if keep == nil {
		return "", false
	}
	index.includeMetadata(keep)
	return git.IndexTreeID(index.rows(keep), width)
}

// Each ls-files result is a subsequence of the same stage-zero index.
// Merge it into the selected rows in index order.
func (index *fileIndex) mark(keep []bool, matched string) error {
	next, rest, _ := strings.Cut(matched, "\x00")
	for i, row := range index.all {
		if next == "" {
			return nil
		}
		_, file, _ := strings.Cut(row, "\t")
		if file == next {
			keep[i] = true
			next, rest, _ = strings.Cut(rest, "\x00")
		}
	}
	if next != "" {
		return fmt.Errorf("git ls-files returned %q outside the source index order", next)
	}
	return nil
}

// A directory's files are contiguous in index order. If any were selected,
// the nearest selected path before or after its metadata shares that prefix.
func (index *fileIndex) includeMetadata(keep []bool) {
	previous, next := -1, 0
	for i, row := range index.all {
		if keep[i] {
			previous = i
			continue
		}
		if !strings.HasSuffix(row, ".gitignore") && !strings.HasSuffix(row, ".gitattributes") {
			continue
		}
		_, file, _ := strings.Cut(row, "\t")
		dir, name := path.Split(file)
		if name != ".gitignore" && name != ".gitattributes" {
			continue
		}
		below := func(pos int) bool {
			_, file, _ := strings.Cut(index.all[pos], "\t")
			return strings.HasPrefix(file, dir)
		}
		next = max(next, i+1)
		for next < len(keep) && !keep[next] {
			next++
		}
		keep[i] = previous >= 0 && below(previous) || next < len(keep) && below(next)
	}
}

func (index *fileIndex) rows(keep []bool) string {
	size := 0
	for i, selected := range keep {
		if selected {
			size += len(index.all[i]) + 1
		}
	}
	var entries strings.Builder
	entries.Grow(size)
	for i, selected := range keep {
		if selected {
			entries.WriteString(index.all[i])
			entries.WriteByte(0)
		}
	}
	return entries.String()
}

// Different source trees can select identical files. Hash the exact index
// input (modes, object IDs and paths) so we needn't retain large listings.
// Keys are 32 raw bytes for an index, or the full hex tree ID (40 or 64
// bytes) when the selection already knows the result before writing it.
type subsetCache map[string]string

func (cache subsetCache) writeSubset(git func(string, ...string) (string, error), entries string) (string, string, error) {
	digest := sha256.Sum256([]byte(entries))
	key := string(digest[:])
	if tree, ok := cache[key]; ok {
		return tree, "", nil
	}
	if _, err := git(entries, "update-index", "-z", "--index-info"); err != nil {
		return "", "", err
	}
	subset, err := git("", "write-tree")
	if err == nil {
		cache[key] = subset
	}
	return subset, "", err
}

// Share one source index, listing and set of tool files across the checks
// in a plan. A concurrent plan owns its own temporary files.
func (t *Reader) inputBatch() *Reader {
	return &Reader{repo: t.repo, inputs: t.inputs, matches: t.matches, indexes: fileIndexes{}, trees: map[string]string{}}
}

// Lengths keep pattern boundaries and the two lists distinct, including
// when a path contains quotes or whitespace. This key stays in memory.
func appendSelectionKey(b []byte, tree string, files, always []string) []byte {
	b = binary.AppendUvarint(b, uint64(len(tree)))
	b = append(b, tree...)
	for _, group := range [][]string{files, always} {
		b = binary.AppendUvarint(b, uint64(len(group)))
		for _, s := range group {
			b = binary.AppendUvarint(b, uint64(len(s)))
			b = append(b, s...)
		}
	}
	return b
}
