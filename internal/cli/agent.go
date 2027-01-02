package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/getstackit/trib/internal/setup"
)

var agentCmd = command{
	name: "agent", run: agentCommand,
	help: `  trib agent install                     install the skill for this user in existing
                                         ~/.claude and ~/.codex directories
      --format claude,codex              choose one or both, even on a new machine.
                                         Repeat the flag or separate names with commas.
      --force                            replace a skill whose contents differ
      status                             show local submissions and notification outcomes
      resume on|off                      allow or disable automatic Codex resumption for this user
      stop                               stop listening until the next agent submission
      start                              resume following outstanding submissions
`,
}

func agentCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	if len(args) > 0 && args[0] != "install" {
		return manageAgents(ctx, args)
	}
	if len(args) == 0 {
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

func manageAgents(ctx context.Context, args []string) error {
	h, err := userAgents()
	if err != nil {
		return err
	}
	action := strings.Join(args, " ")
	switch action {
	case "status":
		return h.status(os.Stdout)
	case "listen":
		return h.listen(ctx)
	case "stop", "start", "resume on", "resume off":
	default:
		return errors.New("usage: trib agent install, status, stop, start or resume on|off")
	}
	var bin string
	if action == "resume on" {
		bin, err = codexQueue(ctx)
		if err != nil {
			return err
		}
	}
	if err = h.withBook(func(b *agentBook) error {
		switch action {
		case "stop", "start":
			b.Stopped = action == "stop"
		case "resume on", "resume off":
			b.Codex = bin
		}
		return nil
	}); err != nil {
		return err
	}
	if err = h.ensure(); err != nil {
		return err
	}
	return h.status(os.Stdout)
}

func codexQueue(ctx context.Context) (string, error) {
	bin, err := exec.LookPath("codex")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "queue", "--help")
	cmd.Dir, err = os.UserHomeDir()
	if err != nil {
		return "", err
	}
	cmd.Env = listenerEnv()
	data, err := cmd.Output()
	if err != nil || !strings.Contains(string(data), "--resume") {
		return "", fmt.Errorf("%s must support codex queue --resume", bin)
	}
	return bin, nil
}
