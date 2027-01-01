package cli

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"runtime/debug"

	"github.com/getstackit/trib/internal/engine"
)

var versionCmd = command{
	name: "version", run: versionCommand,
	help: `  trib version                           say which release this is, or which commit
`,
}

func versionCommand(_ context.Context, flags *flag.FlagSet, args []string) error {
	if err := parse(flags, args); err != nil {
		return err
	}
	info, _ := debug.ReadBuildInfo()
	fmt.Println("trib", versionOf(info, engine.Version()))
	return nil
}

// versionOf names the release that a program was built from. Go writes it down, both for go
// install and for a build in a clone that has the release's tag. The commit is what is left
// for the other builds.
func versionOf(info *debug.BuildInfo, commit string) string {
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return cmp.Or(commit, "unknown, as it was built outside a git repository")
}
