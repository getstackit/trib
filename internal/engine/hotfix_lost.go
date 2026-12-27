package engine

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Git says that main has a hotfix as soon as somebody merged it, also if they resolved a
// conflict without what it changed. Whoever promotes main then takes the fix away without
// knowing. trib can't tell whether that was on purpose, so it only points it out.

// leftOut names a file in which a hotfix added a block of lines, if merging the hotfix left out
// that whole block and ref still has none of it. The merge arrived on the main branch with the
// commit in, and tip is the newest hotfix.
//
// A block that is there in part was adapted, and one that is in another file was moved. What a
// later hotfix took out isn't lost, nor what main itself took out once it had it. And a commit
// that names the hotfix says that it does the same.
func (r Repo) leftOut(fix, base, tip, in, ref string) (file string, err error) {
	if named, err := r.naming(fix, base, ref); err != nil || len(named) > 0 {
		return "", err
	}
	blocks, err := r.added(fix)
	if err != nil {
		return "", err
	}
	// Nearly always the lines are in the same files, and the rest of a large repository needn't
	// be searched.
	var files []string
	for _, b := range blocks {
		files = append(files, ":(top,literal)"+b.file)
	}
	slices.Sort(files)
	files = slices.Compact(files)
	for _, look := range []struct {
		commit string
		there  bool // whether the blocks to go on with are there
		specs  []string
	}{{ref, false, files}, {tip, true, files}, {in, false, []string{":/"}}, {ref, false, []string{":/"}}} {
		if len(blocks) == 0 {
			return "", nil
		}
		has, err := r.having(look.commit, blocks, look.specs)
		if err != nil {
			return "", err
		}
		blocks = slices.DeleteFunc(blocks, func(b block) bool {
			return slices.ContainsFunc(b.lines, func(l string) bool { return has[l] }) != look.there
		})
	}
	if len(blocks) == 0 {
		return "", nil
	}
	return blocks[0].file, nil
}

// block has lines that a commit added below each other.
type block struct {
	file  string
	lines []string // with one space between words, and without those that say little
}

func evenly(line string) string { return strings.Join(strings.Fields(line), " ") }

// added returns the blocks that a commit added to its first parent.
func (r Repo) added(commit string) (blocks []block, err error) {
	out, err := r.run("-c", "core.quotePath=false", "diff", "-U0", "--no-renames", "--no-color", "--no-ext-diff",
		"--src-prefix=a/", "--dst-prefix=b/", commit+"^1", commit)
	if err != nil {
		return nil, err
	}
	file, inside := "", false
	for l := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(l, "diff "):
			inside = false
		case strings.HasPrefix(l, "@@"):
			inside = true
			blocks = append(blocks, block{file: file})
		case !inside && strings.HasPrefix(l, "+++ b/"):
			file = strings.TrimSuffix(l[len("+++ b/"):], "\t") // which is there after a name with spaces
		case inside && strings.HasPrefix(l, "+"):
			if l = evenly(l[1:]); len(l) >= 4 && utf8.ValidString(l) { // a brace is everywhere
				last := &blocks[len(blocks)-1]
				last.lines = append(last.lines, l)
			}
		}
	}
	return slices.DeleteFunc(blocks, func(b block) bool { return len(b.lines) == 0 }), nil
}

// having returns those lines of the blocks that some files have at a commit.
func (r Repo) having(commit string, blocks []block, specs []string) (map[string]bool, error) {
	var patterns strings.Builder
	for _, b := range blocks {
		for _, l := range b.lines {
			const space = "[[:space:]]"
			patterns.WriteString("^" + space + "*" + strings.ReplaceAll(regexp.QuoteMeta(l), " ", space+"+") + space + "*$\n")
		}
	}
	f, err := os.CreateTemp("", "trib-lines-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.WriteString(patterns.String())
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return nil, err
	}
	out, err := r.run(append([]string{"grep", "-hIE", "--no-color", "--no-line-number", "--no-column", "-f", f.Name(), commit, "--"}, specs...)...)
	if err != nil && exitCode(err) != 1 { // which only says that there are none
		return nil, err
	}
	has := map[string]bool{}
	for l := range strings.SplitSeq(out, "\n") {
		has[evenly(l)] = true
	}
	return has, nil
}
