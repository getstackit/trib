package engine

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Only touch the checkout directly when it belongs to this process's user.
// A worker has to run even the file operations as the check's account.
func (l *Local) prepareLocal(ctx context.Context, k *kept, commit, common, refs, url string) error {
	run := func(args ...string) error {
		var out bytes.Buffer
		cmd := l.command(ctx, k.dir, &out, "git", args...)
		if args[0] == "init" {
			cmd.Env = append(cmd.Env, "GIT_DEFAULT_REF_FORMAT=files")
		}
		if _, _, err := finish(ctx, cmd); err != nil {
			return fmt.Errorf("git %s: %w\n%s", args[0], err, out.Bytes())
		}
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if k.fresh {
		if err := os.RemoveAll(k.dir); err != nil {
			return err
		}
		if err := os.MkdirAll(k.dir, 0755); err != nil {
			return err
		}
		if err := run("init", "--quiet", "--template="); err != nil {
			return err
		}
	}

	// An earlier check could have changed any of the files. Limit writes
	// to this checkout and replace old files instead of following links.
	if info, err := os.Lstat(k.dir); err != nil || !info.IsDir() {
		return fmt.Errorf("missing checkout directory %s", k.dir)
	}
	root, err := os.OpenRoot(k.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	admin, err := root.OpenRoot(".git")
	if err != nil {
		return err
	}
	defer admin.Close()
	if !k.fresh {
		if err := admin.RemoveAll("refs"); err != nil {
			return err
		}
		if err := admin.Mkdir("refs", 0755); err != nil {
			return err
		}
		if err := admin.MkdirAll("objects/info", 0755); err != nil {
			return err
		}
	}
	shallow, err := os.ReadFile(filepath.Join(common, "shallow"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for name, data := range map[string][]byte{
		"shallow":                 shallow,
		"packed-refs":             []byte(refs),
		"objects/info/alternates": []byte(common + "/objects\n"),
		"HEAD":                    []byte(commit + "\n"),
	} {
		if err := admin.Remove(name); err != nil && !os.IsNotExist(err) {
			return err
		}
		if data != nil {
			if err := admin.WriteFile(name, data, 0644); err != nil {
				return err
			}
		}
	}
	if url != "" {
		origin := "[remote \"origin\"]\n\turl = \"" + quoteConfigValue.Replace(url) + "\"\n"
		config, err := admin.ReadFile("config")
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if k.fresh {
			if err := admin.WriteFile("config", append(config, origin...), 0644); err != nil {
				return err
			}
		} else if !keptOrigin(string(config), origin) {
			if err := run("config", "remote.origin.url", url); err != nil {
				return err
			}
		}
	}
	if k.fresh && l.populate != nil {
		if done, err := l.populate(k.dir, filepath.Join(k.dir, ".git"), commit); done || err != nil {
			return err
		}
	}
	if err := run("-c", "core.hooksPath=/dev/null", "reset", "--quiet", "--hard"); err != nil || k.fresh {
		return err
	}
	return run("-c", "core.hooksPath=/dev/null", "clean", "-ffdq")
}

// Recognize only the single core section from init followed by exactly
// the origin we wrote. Leave includes, continuations and edits to Git.
func keptOrigin(config, origin string) bool {
	core, ok := strings.CutSuffix(config, origin)
	return ok && strings.HasPrefix(core, "[core]\n") && strings.HasSuffix(core, "\n") &&
		!strings.ContainsAny(core[1:], "[\\")
}
