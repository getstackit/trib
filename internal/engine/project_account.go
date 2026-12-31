package engine

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// longestAccount is the most characters that Linux takes for the name of a user.
const longestAccount = 32

// accountName is the user that runs a project's checks, next to the one that a worker was given.
func (a *account) accountName(project string) string {
	name := a.name + "-" + project
	if len(name) <= longestAccount {
		return name
	}
	sum := fmt.Sprintf("-%x", sha256.Sum256([]byte(project)))[:9]
	return name[:longestAccount-len(sum)] + sum
}

// forProject returns a user that only runs the checks of one project, and makes it if there is none.
// Its home begins as a copy of this one's, which no project's checks can write to, so that it
// has the same tools and warm caches.
func (a *account) forProject(project string) (*account, error) {
	name := a.accountName(project)
	own, err := lookupAccount(name)
	if err != nil {
		home := filepath.Join(filepath.Dir(a.home), name)
		out, failed := exec.Command("useradd", "--no-create-home", "--home-dir", home, "--shell", "/bin/sh", "--user-group", name).CombinedOutput()
		// Another worker on this machine may have been first.
		if own, err = lookupAccount(name); err != nil {
			return nil, fmt.Errorf("making the user %s, so that projects can't reach each other's files: %w\n%s", name, errors.Join(failed, err), out)
		}
	}
	if own.uid == 0 || own.uid == a.uid || own.gid == 0 || own.gid == a.gid {
		return nil, fmt.Errorf("the user %s isn't apart from root and %s", name, a.name)
	}
	if _, err := os.Lstat(own.home); errors.Is(err, fs.ErrNotExist) {
		if err := a.copyHome(own); err != nil {
			return nil, fmt.Errorf("making the home of %s: %w", name, err)
		}
	} else if err != nil {
		return nil, err
	}
	return own, os.Chmod(own.home, 0o700)
}

// copyHome puts the home in place in one step, so that a worker that is stopped halfway leaves none.
func (a *account) copyHome(own *account) error {
	temp, err := os.MkdirTemp(filepath.Dir(own.home), ".trib-home-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	if _, err := os.Stat(a.home); err == nil {
		if out, err := exec.Command("cp", "-a", a.home+"/.", temp).CombinedOutput(); err != nil {
			return fmt.Errorf("%w\n%s", err, strings.TrimSpace(string(out)))
		}
	}
	if err := os.Chmod(temp, 0o700); err != nil {
		return err
	}
	if err := own.give(temp); err != nil {
		return err
	}
	if err := os.Rename(temp, own.home); err != nil {
		if _, there := os.Lstat(own.home); there != nil {
			return err
		}
	}
	return nil
}

// closeTo lets only the account's group and root into a directory.
func (a *account) closeTo(dir string) error {
	if err := os.Chown(dir, 0, a.gid); err != nil {
		return err
	}
	return os.Chmod(dir, 0o750)
}
