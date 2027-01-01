package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/getstackit/trib/internal/engine"
)

var hookCmd = command{
	name: "hook", run: hookCommand, shared: refHelp + localHelp,
	help: `  trib hook risk [branch]                show what the hook that says how risky work is would
                                         hear about a branch, what it answers, and what trib
                                         would do then; it runs here and changes nothing
      -use name                          the hook to ask, instead of the one in trib.yaml;
                                         or the path of a program, such as ./my-rules
      -queued agent                      as if an agent, or a person, had queued it
      -approved ann,kim                  as if they had approved its pull requests
      -json                              show it for programs
`,
}

func hookCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	if len(args) == 0 || args[0] != "risk" {
		return errors.New("only the hook for risk can be tried, with trib hook risk")
	}
	var try engine.RiskTrial
	var approved string
	var asJSON bool
	repo := repositoryFlags(flags)
	flags.StringVar(&try.Use, "use", "", "")
	flags.StringVar(&try.Queued, "queued", "", "")
	flags.StringVar(&approved, "approved", "", "")
	flags.BoolVar(&asJSON, "json", false, "")
	args = args[1:]
	// Flags can go behind the branch too.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		try.Branch, args = args[0], args[1:]
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if rest := flags.Args(); len(rest) > 1 || len(rest) == 1 && try.Branch != "" {
		return errors.New("trib hook risk takes one branch")
	} else if len(rest) == 1 {
		try.Branch = rest[0]
	}
	if try.Queued != "" && try.Queued != "agent" && try.Queued != "person" {
		return errors.New("-queued needs agent or person")
	}
	try.Approved = strings.FieldsFunc(approved, func(r rune) bool { return r == ',' || r == ' ' })
	t, err := repo.open()
	if err != nil {
		return err
	}
	result, err := t.TryRisk(ctx, repo.ref, try)
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(os.Stdout, result)
	}
	return writeRiskTrial(os.Stdout, result)
}

func writeRiskTrial(out io.Writer, r *engine.RiskTrialResult) error {
	work := r.Question.Work[0]
	question, err := json.MarshalIndent(work, "  ", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s hears about %s:\n  %s\n", r.Program, work.Branch, question)
	if work.Review == "" {
		fmt.Fprintln(out, "  (nothing about reviews, because trib doesn't know of any here)")
	}
	if r.Answer == nil {
		fmt.Fprintln(out, "it leaves this commit out")
	} else {
		answer, err := json.MarshalIndent(r.Answer, "  ", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "it answers:\n  %s\n", answer)
	}
	switch {
	case r.Held != "":
		fmt.Fprintf(out, "so the work waits: %s\n", r.Held)
	case r.Risk != nil && len(r.Risk.Checks) > 0:
		fmt.Fprintf(out, "so the hook lets it land once it passes %s and the usual checks, tested by itself\n", strings.Join(r.Risk.Checks, ", "))
	case r.Risk != nil && r.Risk.Alone:
		fmt.Fprintln(out, "so the hook lets it land once it passes the usual checks, tested by itself")
	default:
		fmt.Fprintln(out, "so the hook lets it land once it passes the usual checks")
	}
	return nil
}
