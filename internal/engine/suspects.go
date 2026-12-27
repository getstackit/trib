package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/git"
)

// batchInputs describes the original merges even if the queue has moved
// while checks ran. Each tree is the result of adding one request in order.
type batchInputs struct {
	head   string
	merges mergedBatch
	below  map[string][]Request
}

// suspects finds the work that can be to blame for a failed batch: what changed files that
// a failed check gets to see, or trib.yaml, which says what the checks are. It is only a
// hint about what to try next, since other work can fail by itself once it is without
// the work that it shares commits with.
func (t *Trib) suspects(batch batchInputs, failed []plannedCheck) ([]Request, error) {
	type inputs struct {
		settings string
		keys     []EvidenceKey
	}
	before, err := t.repo.tree(batch.head)
	if err != nil {
		return nil, err
	}
	trees := make([]string, 1, len(batch.merges)+1)
	trees[0] = before
	for _, merge := range batch.merges {
		trees = append(trees, string(merge.tree))
	}
	settings := t.repo.settingsIDs(trees)
	seen := func(tree string) (inputs, error) {
		keys := make([]EvidenceKey, 0, len(failed))
		for _, c := range failed {
			in, err := t.input(c, tree)
			if err != nil {
				return inputs{}, err
			}
			keys = append(keys, in.key(c))
		}
		return inputs{settings[tree], keys}, nil
	}
	was, err := seen(before)
	if err != nil {
		return nil, err
	}
	var found []Request
	for _, merge := range batch.merges {
		q := merge.request
		now, err := seen(string(merge.tree))
		if err != nil {
			return nil, err
		}
		// What builds on a suspect can't land without it.
		on := slices.ContainsFunc(batch.below[q.SHA], func(p Request) bool { return contains(found, p.SHA) })
		if on || was.settings != now.settings || !slices.Equal(was.keys, now.keys) {
			found = append(found, q)
		}
		was = now
	}
	return found, nil
}

// settingsIDs compares the file itself, regardless of the paths a check
// selects. Share pack indexes across the batch and ask Git once for any
// trees we couldn't read. A missing file has the empty ID as before.
func (r Repo) settingsIDs(trees []string) map[string]string {
	ids := make(map[string]string, len(trees))
	dirs, ok := r.gitDirs()
	local := ok && r.plainHistory()
	reader := git.ObjectReader{Dirs: dirs}
	defer reader.Close()
	var missing []string
	for _, tree := range trees {
		if _, seen := ids[tree]; seen {
			continue
		}
		ids[tree] = ""
		if !isID(tree) {
			ids[tree], _ = r.git("rev-parse", "--verify", "--quiet", tree+":"+config.File)
			continue
		}
		if local {
			if kind, data, ok := reader.Read(tree); ok && kind == "tree" {
				ids[tree], _ = git.TreeEntry(data, len(tree), config.File)
			}
		}
		if ids[tree] == "" {
			missing = append(missing, tree)
		}
	}
	if len(missing) > 0 {
		r.readSettingsIDs(missing, ids)
	}
	return ids
}

func (r Repo) readSettingsIDs(trees []string, ids map[string]string) {
	var in strings.Builder
	for _, tree := range trees {
		in.WriteString(tree + ":" + config.File + "\n")
	}
	out, err := r.commands().Input(context.Background(), in.String(), "cat-file", "--batch-check=%(objectname)")
	lines := strings.Split(out, "\n")
	for i, tree := range trees {
		switch {
		case err == nil && len(lines) == len(trees) && isID(lines[i]):
			ids[tree] = lines[i]
		case err == nil && len(lines) == len(trees) && lines[i] == tree+":"+config.File+" missing":
			ids[tree] = ""
		default:
			// One bad tree must not hide changes in the rest of the batch.
			ids[tree], _ = r.git("rev-parse", "--verify", "--quiet", tree+":"+config.File)
		}
	}
}
