package engine

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/getstackit/trib/internal/git"
)

// All writes to a simulation's bare origin are pushes, either in
// party.start (including lost replies) or world.setUp (including races).
// Between pushes, clients asking for the same namespaces can share a
// single read. Don't serialize pushes or retain a walk across a write.
type simRefView struct {
	mu      sync.Mutex
	writers int
	views   map[string]git.RefSnapshot
}

func (v *simRefView) writing() func() {
	v.mu.Lock()
	v.writers++
	clear(v.views)
	v.mu.Unlock()
	return func() {
		v.mu.Lock()
		v.writers--
		v.mu.Unlock()
	}
}

func (v *simRefView) read(repo Repo, under ...string) (git.RefSnapshot, bool) {
	if v == nil {
		return fixtureRefs(repo, under...)
	}
	v.mu.Lock()
	if v.writers != 0 {
		v.mu.Unlock()
		return repo.refs(under...)
	}
	defer v.mu.Unlock()
	key := strings.Join(under, "\x00")
	if refs, hit := v.views[key]; hit {
		return refs, true
	}
	refs, ok := repo.refs(under...)
	if ok {
		if v.views == nil {
			v.views = make(map[string]git.RefSnapshot)
		}
		v.views[key] = refs
	}
	return refs, ok
}

// Simulated client and watcher clones and their bare origin have fixed config and no hooks.
// Keep Git running for its lifetime, with one transaction per original
// command. Faults still apply before each command in party.run.
type simRefWriter struct {
	mu  sync.Mutex
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func (w *simRefWriter) update(p *party, dir string, env []string, input string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cmd == nil {
		cmd := exec.Command("git", "update-ref", "--stdin")
		cmd.Dir, cmd.Env = dir, env
		in, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			in.Close()
			return err
		}
		// Avoid a background pipe copier that would stall the simulated clock.
		cmd.Stderr = cmd.Stdout
		if err := cmd.Start(); err != nil {
			return err
		}
		if p != nil {
			p.count("git commands")
		}
		w.cmd, w.in, w.out = cmd, in, bufio.NewReader(out)
	}
	if _, err := io.WriteString(w.in, "start\n"+input+"commit\n"); err != nil {
		w.stop()
		return err
	}
	for _, want := range []string{"start: ok\n", "commit: ok\n"} {
		got, err := w.out.ReadString('\n')
		if err != nil || got != want {
			// A rejected lease kills update-ref. Never replay an uncertain write.
			w.stop()
			if err != nil {
				return err
			}
			return fmt.Errorf("update-ref: %s", got)
		}
	}
	return nil
}

func (w *simRefWriter) stop() {
	w.in.Close()
	io.Copy(io.Discard, w.out)
	w.cmd.Wait()
	profileCommand(w.cmd, "update-ref")
	w.cmd = nil
}

func (w *simRefWriter) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cmd != nil {
		w.stop()
	}
}

func TestSimulationRefTransactions(t *testing.T) {
	_, f, p := simulationClones(t)
	p.refs = new(simRefWriter)
	defer p.refs.close()
	head := f.git("rev-parse", "HEAD")
	write := func(input string) error { return p.refs.update(p, f.repo.Dir, nil, input) }
	create := "create refs/trib/a " + head + "\n"
	if err := write(create); err != nil {
		t.Fatal(err)
	}
	if err := write("create refs/trib/b " + head + "\n" + create); err == nil {
		t.Fatal("stale lease accepted")
	}
	if got, err := f.repo.ref("refs/trib/b"); err != nil || got != "" {
		t.Fatal("partial update", got, err)
	}
	if err := write("delete refs/trib/a " + head + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := write(create); err != nil {
		t.Fatal(err)
	}
	if p.seen["git commands"] != 2 {
		t.Fatal(p.seen)
	}
}

func TestSimulationRefViewDuringPush(t *testing.T) {
	a, _, p := simulationClones(t)
	origin, ok := p.localOrigin()
	if !ok {
		t.Fatal("missing bare origin")
	}
	v := new(simRefView)
	const ref = "refs/heads/main"
	check := func(want string) {
		t.Helper()
		if refs, ok := v.read(origin, "refs/heads/"); !ok || refs.ID(ref) != want {
			t.Fatalf("got %v, want main at %s", refs, want)
		}
	}
	first := a.git("rev-parse", "main")
	second := a.more("next")
	check(first)
	endOne, endTwo := v.writing(), v.writing()
	a.git("push", "-q", "origin", "main")
	check(second)
	endOne()
	check(second)
	a.git("push", "-qf", "origin", first+":"+ref)
	endTwo()
	check(first)
}
