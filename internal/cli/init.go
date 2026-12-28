package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/getstackit/trib/adapters/ci"
	"github.com/getstackit/trib/internal/git"
	"github.com/getstackit/trib/internal/setup"
)

func initCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	dry := flags.Bool("dry-run", false, "")
	shared := flags.Bool("shared", false, "")
	split := flags.String("split-mise", "", "")
	var groups []string
	flags.Func("mise", "", func(value string) error {
		groups = append(groups, value)
		return nil
	})
	if err := parse(flags, args); err != nil {
		return err
	}
	top, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return fmt.Errorf("trib init has to run in a git repository with a working copy: %w", err)
	}
	sources := ci.Sources
	if len(groups) > 0 {
		sources = []setup.Source{setup.Mise(groups)}
	}
	if *split != "" {
		if len(groups) > 0 {
			return fmt.Errorf("choose -mise or -split-mise")
		}
		sources = []setup.Source{setup.SplitMise(*split)}
	}
	if *shared {
		sources = append([]setup.Source{setup.Shared}, sources...)
	}
	root := strings.TrimSuffix(string(top), "\n")
	if err := setup.DraftProject(root, os.Stdout, *dry, sources...); err != nil {
		return err
	}
	return hookAdvice(ctx, git.Repository{Dir: root}, os.Stdout)
}
