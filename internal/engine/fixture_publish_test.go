package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v6/plumbing"
)

// publishFixture only runs after plainOrigin and preparePush have checked
// the bare template and transferred the objects. Lock against other Git
// writers, and against a mirror walking two namespaces mid-transaction.
// Only defer to Git before publication starts.
func publishFixture(remote Repo, input string) (bool, error) {
	s := sessionFor(remote)
	dirs, ok := remote.gitDirs()
	if !ok || dirs.Common != remote.Dir || s == nil || filepath.Clean(remote.Dir) != remote.Dir {
		return false, nil
	}
	s.refs.mu.Lock()
	defer s.refs.mu.Unlock()
	for _, name := range []string{"packed-refs", "logs", "reftable"} {
		if _, err := os.Lstat(filepath.Join(remote.Dir, name)); !os.IsNotExist(err) {
			return false, nil
		}
	}
	type change struct {
		path, lock string
		remove     bool
	}
	var changes []change
	defer func() {
		for _, c := range changes {
			if c.lock != "" {
				os.Remove(c.lock)
			}
		}
	}()
	// Only the three literal forms produced by Transaction.UpdateRefInput.
	for line := range strings.Lines(input) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), " ")
		if len(fields) < 3 || len(fields) > 4 {
			return false, nil
		}
		op, name, next := fields[0], fields[1], fields[2]
		if !strings.HasPrefix(name, "refs/") || plumbing.ReferenceName(name).Validate() != nil || !isID(next) {
			return false, nil
		}
		dir := remote.Dir
		for part := range strings.SplitSeq(filepath.Dir(name), "/") {
			dir = filepath.Join(dir, part)
			for _, pending := range changes {
				if pending.path == dir {
					return false, nil
				}
			}
			info, err := os.Lstat(dir)
			if os.IsNotExist(err) {
				if os.Mkdir(dir, 0755) != nil {
					return false, nil
				}
			} else if err != nil || !info.IsDir() {
				return false, nil
			}
		}
		at := filepath.Join(remote.Dir, name)
		f, err := os.OpenFile(at+".lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return false, nil
		}
		changes = append(changes, change{at, f.Name(), op == "delete"})
		if op != "delete" {
			_, err = f.WriteString(next + "\n")
		}
		if errors.Join(err, f.Close()) != nil {
			return false, nil
		}
		if info, err := os.Lstat(at); !os.IsNotExist(err) && (err != nil || !info.Mode().IsRegular()) {
			return false, nil
		}
		old, ok := remote.singleRef(name)
		if !ok {
			return false, nil
		}
		switch op {
		case "create":
			if len(fields) != 3 || old != "" {
				return false, nil
			}
		case "update":
			if len(fields) == 4 && fields[3] != old {
				return false, nil
			}
		case "delete":
			if len(fields) != 3 || next != old {
				return false, nil
			}
			continue
		default:
			return false, nil
		}
		if kind, _, ok := remote.object(next); !ok || kind != "commit" {
			return false, nil
		}
	}
	for i, c := range changes {
		if c.remove {
			if err := os.Remove(c.path); err != nil {
				return true, err
			}
		} else {
			if err := os.Rename(c.lock, c.path); err != nil {
				return true, err
			}
			changes[i].lock = ""
		}
	}
	return true, nil
}

func TestFixturePublishLeases(t *testing.T) {
	a, _ := twoMachines(t)
	r, ok := plainOrigin(a.repo)
	if !ok {
		t.Fatal("no bare origin")
	}
	id := a.git("rev-parse", "HEAD")
	const task = "refs/heads/task"
	const request = "refs/trib/requests/main/task"
	create := "create " + task + " " + id + "\ncreate " + request + " " + id + "\n"
	remove := "delete " + task + " " + id + "\ndelete " + request + " " + id + "\n"
	check := func(input string, want bool) {
		t.Helper()
		if done, err := publishFixture(r, input); err != nil || done != want {
			t.Fatal(input, done, err)
		}
	}
	check(strings.Replace(create, request, task+"/child", 1), false)
	check(create, true)
	check("update "+task+" "+id+" "+id+"\n", true)
	check(strings.Replace(remove, request+" "+id, request+" "+strings.Repeat("1", len(id)), 1), false)
	lock := filepath.Join(r.Dir, request+".lock")
	if err := os.WriteFile(lock, nil, 0644); err != nil {
		t.Fatal(err)
	}
	check(remove, false)
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	check(remove, true)
	check(create, true)
	if _, err := r.run("fsck", "--strict"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run("pack-refs", "--all"); err != nil {
		t.Fatal(err)
	}
	check(remove, false)
}

func BenchmarkFixturePublish(b *testing.B) {
	r := Repo{Dir: b.TempDir()}
	if err := os.CopyFS(r.Dir, os.DirFS(filepath.Join(templates(), "bare"))); err != nil {
		b.Fatal(err)
	}
	tree, err := r.run("mktree")
	if err != nil {
		b.Fatal(err)
	}
	id, err := r.run("commit-tree", tree, "-m", "task")
	if err != nil {
		b.Fatal(err)
	}
	shareGit(b, r)
	tx := []string{"create refs/heads/task " + id + "\ncreate refs/trib/requests/main/task " + id + "\n", "delete refs/heads/task " + id + "\ndelete refs/trib/requests/main/task " + id + "\n"}
	for _, method := range []string{"shared-git", "loose"} {
		b.Run(method, func(b *testing.B) {
			for b.Loop() {
				var w simRefWriter
				for range 3 {
					for _, input := range tx {
						if method == "shared-git" {
							if err := w.update(nil, r.Dir, nil, input); err != nil {
								b.Fatal(err)
							}
						} else if ok, err := publishFixture(r, input); !ok || err != nil {
							b.Fatal("fallback", err)
						}
					}
				}
				w.close()
			}
		})
	}
}
