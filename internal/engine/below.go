package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/protocol"
)

// ErrBelow means that work would take a branch along that nobody handed over.
const ErrBelow RejectionError = "it builds on work that isn't handed over"

// notHandedOver names the branches that some work builds on and that the target would get
// with it, though nobody asked for that, lowest first. It goes by the commits of the work,
// child before parent. What isn't pushed counts too, since it lands all the same.
func (r Repo) notHandedOver(work []workCommit, markers []marker, branch, target string) ([]string, error) {
	commits, parents := map[string]workCommit{}, map[string][]string{}
	for _, c := range work {
		commits[c.sha], parents[c.sha] = c, c.parents
	}
	handed := map[string]bool{}
	for _, c := range work { // another name for the same work isn't below it
		if !c.says() {
			handed[c.sha] = true
			break
		}
	}
	for _, m := range markers {
		if _, ok := commits[m.head]; ok {
			for sha := range reachable(parents, m.head) {
				handed[sha] = true
			}
		}
	}
	const local = "refs/heads/"
	refs, err := r.listRefs(local, protocol.Branches)
	if err != nil {
		return nil, err
	}
	below := map[string]string{} // the name for a branch's last commit
	for line := range strings.Lines(refs) {
		sha, ref, _ := strings.Cut(strings.TrimSpace(line), " ")
		name, ok := strings.CutPrefix(ref, local)
		if !ok {
			name = strings.TrimPrefix(ref, protocol.Branches)
		}
		if name == branch || name == target || strings.HasPrefix(name, protocol.RequestBranches) || isHotfixBranch(name) {
			continue
		}
		c, found := commits[sha]
		for found && c.says() { // it only announces the work
			c, found = commits[c.parents[0]]
		}
		if !found || handed[c.sha] {
			continue
		}
		if below[c.sha] == "" { // two names can have the same work
			below[c.sha] = name
		}
	}
	var names []string
	for _, c := range slices.Backward(work) {
		if name := below[c.sha]; name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

// tellBelow says what to do about work below that nobody handed over.
func (t *Trib) tellBelow(names []string, target string) {
	first := "that"
	if len(names) > 1 {
		first = "each of them, the lowest first"
	}
	fmt.Fprintf(t.out, "not handed over, since %s would also get %s, which this is built on and nobody handed over. Run trib land on %s. If all of it is ready to land, add -with-below\n",
		target, strings.Join(names, " and "), first)
}
