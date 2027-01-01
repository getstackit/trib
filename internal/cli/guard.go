package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/setup"
)

var guardCmd = command{
	name: "guard", run: guardCommand,
	help: `  trib guard [on|off]                    say whether this clone's git hooks keep work from
                                         going around trib, or turn them on or off: one
                                         refuses a push to main, and one says which checks
                                         a commit has no pass for
      -ref main                          the branch that work lands on; flags go first
      -commit-only                       change just the pre-commit hook, leaving pushes alone
      -checks                            check staged files in pre-commit instead of warning
      -share                             check and share local passes in commit messages
      -only fmt,lint                     check just these names in pre-commit
      -run script/trib                   what the hooks run, if not the trib on the PATH
`,
}

func guardCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	g := setup.Guard{Out: os.Stdout}
	flags.BoolVar(&g.CommitOnly, "commit-only", false, "")
	flags.BoolVar(&g.Share, "share", false, "")
	flags.BoolVar(&g.Checks, "checks", false, "")
	flags.StringVar(&g.Only, "only", "", "")
	flags.StringVar(&g.Ref, "ref", "main", "")
	flags.StringVar(&g.Program, "run", "trib", "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if g.CommitOnly && g.Share {
		return errors.New("choose -commit-only or -share")
	}
	do := flags.Arg(0)
	if do == "commit-msg" {
		if flags.NArg() != 2 {
			return errors.New("commit-msg needs the message file")
		}
		t, err := engine.Open(".", io.Discard, engine.Options{Jobs: 1})
		if err != nil {
			return err
		}
		return t.AttachPasses(ctx, g.Ref, flags.Arg(1))
	}
	if do == "pre-commit" {
		repo := git.Repository{Dir: "."}
		tree, err := repo.WriteTree(ctx)
		if err != nil {
			return err
		}
		if tree == os.Getenv("TRIB_COMMIT_TREE") {
			return nil
		}
		if has, err := repo.Run(ctx, "ls-tree", "--name-only", tree, "--", config.File); err != nil {
			return err
		} else if has == "" {
			common, err := repo.Run(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
			if err != nil {
				return err
			}
			if _, err := os.Stat(filepath.Join(common, "trib", config.File)); os.IsNotExist(err) {
				return nil
			} else if err != nil {
				return err
			}
		}
		if _, err := repo.Run(ctx, "rev-parse", "--verify", "HEAD"); err != nil {
			return nil
		} // initial commit
		return runCheck(ctx, engine.CommitOptions{Target: g.Ref, Only: strings.FieldsFunc(flags.Arg(1), func(c rune) bool { return c == ',' })}, runtime.GOMAXPROCS(0), false, true)
	}
	if g.Only != "" {
		g.Checks = true
	}
	if do != "pre-push" && flags.NArg() > 1 {
		return errors.New("usage: trib guard [-ref main] [-run trib] [on|off]; flags go first")
	}
	switch do {
	case "pre-push": // git runs this
		return guardPush(ctx, git.Repository{Dir: "."}, os.Stdin, g.Ref, flags.Arg(1), flags.Arg(2))
	case "post-commit": // and this, whose status it ignores
		t, err := engine.Open(".", io.Discard, engine.Options{Jobs: 1})
		if err != nil {
			return err
		}
		missing, err := t.Unproven(ctx, g.Ref)
		if len(missing) > 0 {
			fmt.Fprintln(os.Stderr, sayUnproven(missing))
		}
		return err
	}
	top, err := git.Repository{Dir: "."}.TopLevel(ctx)
	if err != nil {
		return err
	}
	g.Repo = git.Repository{Dir: top}
	switch do {
	case "":
		return g.State(ctx)
	case "on":
		return g.On(ctx)
	case "off":
		return g.Off(ctx)
	}
	return fmt.Errorf("trib guard can be on or off, not %q", do)
}

func sayUnproven(checks []string) string {
	return fmt.Sprintf("trib: this commit has no pass yet for %s\n"+
		"trib commit runs the checks before it commits, and the next one covers this commit too", strings.Join(checks, ", "))
}

// guardPush refuses to push to the branch that trib lands work on. It gets what git tells a
// pre-push hook: the remote's name and address, and a line for each ref. The first push of the
// branch goes through, because trib has nothing to land on before that.
func guardPush(ctx context.Context, repo git.Repository, in io.Reader, ref, remote, url string) error {
	const origin = "origin" // the only remote that trib lands on
	if remote != origin {
		// Git gives the address as the name if that is what somebody pushed to.
		if at, err := repo.Run(ctx, "remote", "get-url", "--push", origin); err != nil || at != url {
			return nil
		}
	}
	lines := bufio.NewScanner(in)
	for lines.Scan() {
		f := strings.Fields(lines.Text()) // local ref, local commit, remote ref, remote commit
		if len(f) != 4 || f[2] != git.Branch(ref).String() || strings.Trim(f[3], "0") == "" {
			continue
		}
		return pushError(ref)
	}
	return lines.Err()
}

// pushError says that somebody pushed to the branch that trib lands work on.
type pushError string

func (e pushError) Error() string {
	return fmt.Sprintf("nothing was pushed, because work gets onto %[1]s with trib land\n"+
		"if it is on %[1]s here, make a branch of it with git switch -c first\n"+
		"git push --no-verify pushes anyway, for when a person decided that it has to", string(e))
}
