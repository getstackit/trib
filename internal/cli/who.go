package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/getstackit/trib/internal/engine"
)

var whoCmd = command{name: "who", shared: localHelp, run: whoCommand, help: `  trib who [-ref main] [-json] commit    identify a commit and the landing that brought it in
`}

func whoCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	repo := repositoryFlags(flags)
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("name one commit to look up")
	}
	reader, err := repo.reader()
	if err != nil {
		return err
	}
	a, err := reader.Who(ctx, repo.ref, flags.Arg(0))
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(os.Stdout, a)
	}
	fmt.Printf("%s by %s\n", a.Commit, a.Author)
	show := func(m engine.Makers) {
		if m.Person != "" {
			fmt.Println("  for", m.Person)
		}
		for _, agent := range m.Agents {
			fmt.Println("  agent", agent.Name, agent.Session)
		}
	}
	show(a.Makers)
	l := a.Landing
	if l == nil {
		if a.State == "off-target" {
			fmt.Println("not on", repo.ref)
		} else {
			fmt.Println("no recorded landing on", repo.ref)
		}
		return nil
	}
	fmt.Printf("%s from %s landed on %s as %s\n", l.Request, l.Branch, repo.ref, l.Commit)
	if l.Scope != "" {
		fmt.Println("  scope", l.Scope)
	}
	if l.ID != "" {
		fmt.Println("  landing", l.ID)
	}
	if l.Run != "" {
		fmt.Printf("  run %s (%d together)\n", l.Run, l.Together)
	}
	if l.Commit != a.Commit && (len(a.Contributors.Agents) > 0 || a.Contributors.Person != "") {
		fmt.Println("Contributors to the landing")
		show(*a.Contributors)
	}
	for _, pr := range a.Pulls {
		fmt.Printf("  pull request #%d %s\n", pr.Number, pr.URL)
	}
	if len(a.Evidence) > 0 {
		fmt.Println("  evidence for", strings.Join(a.Evidence, ", "))
	}
	return nil
}
