package setup

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/getstackit/trib/skills"
)

const skillPath = "/skills/trib/SKILL.md"

// InstallSkill installs the embedded skill for one user, independent of any project.
func InstallSkill(home string, out io.Writer, formats []string, force bool) error {
	top, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer top.Close()
	dirs, err := agentDirs(top, formats)
	if err != nil {
		return err
	}

	// Check all selected files before changing any of them.
	var pending []string
	for _, dir := range dirs {
		name := dir + skillPath
		info, err := top.Lstat(name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		case !info.Mode().IsRegular():
			return fmt.Errorf("~/%s is not a regular file", name)
		default:
			have, err := top.ReadFile(name)
			if err != nil {
				return err
			}
			if string(have) == skills.Trib {
				fmt.Fprintf(out, "~/%s is up to date\n", name)
				continue
			}
			if !force {
				return fmt.Errorf("~/%s differs from the bundled skill, use --force to replace it", name)
			}
		}
		pending = append(pending, name)
	}
	for _, name := range pending {
		if err := writeSkill(top, name, force); err != nil {
			return err
		}
		fmt.Fprintf(out, "wrote ~/%s\n", name)
	}
	return nil
}

func agentDirs(top *os.Root, formats []string) ([]string, error) {
	var dirs []string
	if len(formats) == 0 {
		for _, dir := range []string{".claude", ".codex"} {
			info, err := top.Stat(dir)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if info.IsDir() {
				dirs = append(dirs, dir)
			}
		}
		if len(dirs) == 0 {
			return nil, errors.New("found neither ~/.claude nor ~/.codex, choose --format claude or --format codex")
		}
		return dirs, nil
	}
	for _, value := range formats {
		for part := range strings.SplitSeq(value, ",") {
			format := strings.ToLower(strings.TrimSpace(part))
			if format == "claude-code" {
				format = "claude"
			}
			if format != "claude" && format != "codex" {
				return nil, fmt.Errorf("unknown agent format %q, choose claude or codex", part)
			}
			if !slices.Contains(dirs, "."+format) {
				dirs = append(dirs, "."+format)
			}
		}
	}
	return dirs, nil
}

func writeSkill(top *os.Root, name string, force bool) error {
	if !force {
		return create(top, name, []byte(skills.Trib))
	}
	return replace(top, name, []byte(skills.Trib))
}

// Replace the file only after the new copy is complete.
func replace(top *os.Root, name string, data []byte) error {
	tmp := name + "." + rand.Text()
	mode := fs.FileMode(0o644)
	if info, err := top.Lstat(name); err == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := createMode(top, tmp, data, mode); err != nil {
		return err
	}
	if err := top.Rename(tmp, name); err != nil {
		top.Remove(tmp)
		return err
	}
	return nil
}
