package cli

import (
	"context"
	"errors"
	"flag"
	"os"

	"github.com/getstackit/trib/internal/setup"
)

func agentCommand(_ context.Context, flags *flag.FlagSet, args []string) error {
	if len(args) == 0 || args[0] != "install" {
		return errors.New("usage: trib agent install [--format claude,codex] [--force]")
	}
	force := flags.Bool("force", false, "")
	var formats []string
	flags.Func("format", "", func(value string) error {
		formats = append(formats, value)
		return nil
	})
	if err := parse(flags, args[1:]); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return setup.InstallSkill(home, os.Stdout, formats, *force)
}
