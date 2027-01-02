package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/getstackit/trib/internal/engine"
)

var impactCmd = command{
	name: "impact", run: impactCommand, shared: localHelp,
	help: `  trib impact [-ref main] [-graph] [-json] [path ...]
                                         preview first-stage checks, review paths and
                                         overlaps with other work. Name files from the
                                         root or leave them out for the staged tree
      -graph                             compare inputs with dependencies, advice only
      -graph-driver name[,name...]       try these drivers together, implies -graph
`,
}

func impactCommand(ctx context.Context, flags *flag.FlagSet, args []string) error {
	repo := repositoryFlags(flags)
	graph := flags.Bool("graph", false, "")
	driver := flags.String("graph-driver", "", "")
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		return err
	}
	t, err := repo.open()
	if err != nil {
		return err
	}
	var p *engine.ImpactPreview
	switch {
	case *driver != "":
		p, err = t.ImpactWithDriver(ctx, repo.ref, flags.Args(), *driver)
	case *graph:
		p, err = t.ImpactWithGraph(ctx, repo.ref, flags.Args())
	default:
		p, err = t.Impact(ctx, repo.ref, flags.Args())
	}
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSON(os.Stdout, p)
	}
	return writeImpact(os.Stdout, p)
}

func writeImpact(out io.Writer, p *engine.ImpactPreview) error {
	w := bufio.NewWriter(out)
	kind := "committed and staged"
	if p.Planned {
		kind = "planned"
	}
	fmt.Fprintf(w, "%s against %s at %s\n", plural(len(p.Files), kind+" file"), p.Target, short(p.Base))
	if p.StackWarning != "" {
		fmt.Fprintln(w, "Local stack information unavailable:", p.StackWarning)
	}
	for _, d := range p.Dependents {
		fmt.Fprintf(w, "A rewrite may require restacking %s", d.Branch)
		if d.Worktree != "" {
			fmt.Fprintf(w, " in %q", d.Worktree)
		}
		if d.Pull > 0 {
			fmt.Fprintf(w, " (PR #%d)", d.Pull)
		}
		if d.Approved {
			fmt.Fprint(w, ", which would need fresh approval")
		}
		fmt.Fprintln(w)
	}
	if p.Restack != "" {
		fmt.Fprintf(w, "Restack on %s before landing.\n", p.Restack)
	}
	for _, o := range p.Overlaps {
		if o.Unrelated {
			fmt.Fprintf(w, "Can't compare %s, which shares no history.\n", o.Branch)
		}
		for _, file := range o.Conflicts {
			fmt.Fprintf(w, "Conflict with %s (%s) in %q\n", o.Branch, o.State, file)
		}
		for _, file := range o.Shared {
			fmt.Fprintf(w, "Also changed by %s (%s) in %q\n", o.Branch, o.State, file)
		}
	}
	for _, risk := range p.AtRisk {
		fmt.Fprintf(w, "Queued %s could lose passes for %s\n", risk.Branch, strings.Join(risk.Checks, ", "))
	}
	if p.Uncompared > 0 {
		fmt.Fprintf(w, "Could not compare passes for %s.\n", plural(p.Uncompared, "queued request"))
	}
	for _, file := range p.Approval {
		fmt.Fprintf(w, "Needs review for %q\n", file)
	}
	if p.ReviewPulls {
		fmt.Fprintln(w, "Open pull requests need approval for the submitted commits.")
	}
	fmt.Fprintf(w, "\n%s checks\n", p.Stage)
	var affected, reuse int
	var cost float64
	var unknown bool
	for _, c := range p.Checks {
		if c.Affected {
			affected++
		}
		if p.Planned && !c.Affected {
			continue
		}
		what := "affected"
		if !p.Planned {
			switch {
			case c.Reuse != "":
				reuse++
				what = "pass from " + short(c.Reuse)
				if c.Reuse == "local" {
					what = "local pass"
				}
			case c.RunsOn != "":
				what = "deferred to " + c.RunsOn
			default:
				what = "needs a run"
			}
		}
		if c.Reuse == "" {
			if c.TypicalSeconds > 0 {
				what += ", typically " + seconds(c.TypicalSeconds)
				cost += c.TypicalSeconds
			} else {
				unknown = true
			}
		}
		if !p.Planned && c.Affected {
			what += ", inputs changed"
		}
		fmt.Fprintf(w, "  %s  %s\n", c.Name, what)
	}
	fmt.Fprintf(w, "%d of %s affected", affected, plural(len(p.Checks), "check"))
	if !p.Planned {
		fmt.Fprintf(w, ", %d with evidence", reuse)
	}
	if !unknown && cost > 0 {
		fmt.Fprintf(w, ", about %s of check time before parallelism", seconds(cost))
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "The queue may rerun checks after merging.")
	if p.Graph != nil {
		writeGraph(w, p.Graph)
	}
	return w.Flush()
}

func writeGraph(w io.Writer, g *engine.GraphAdvice) {
	title := "Dependency graph"
	if len(g.Drivers) > 0 {
		title += " from " + strings.Join(g.Drivers, ", ")
	} else if g.Driver != "" {
		title += " from " + g.Driver
	}
	fmt.Fprintf(w, "\n%s (advice only, checks unchanged)\n", title)
	if g.Problem != "" {
		fmt.Fprintln(w, g.Problem)
		if len(g.Checks) == 0 {
			return
		}
		fmt.Fprintln(w, "Partial graph. Check missing inputs before drawing conclusions.")
	}
	for _, c := range g.Checks {
		fmt.Fprintf(w, "  %s  %s\n", c.Name, strings.Join(c.Packages, " "))
		if len(c.Transitive) > 0 {
			fmt.Fprintf(w, "    Also needs %s, including %q\n", plural(len(c.Transitive), "transitive input"), c.Transitive[0])
		}
		switch {
		case c.Problem != "":
			fmt.Fprintf(w, "    Cannot compare inputs (%s)\n", c.Problem)
		case len(c.Missing) > 0:
			fmt.Fprintf(w, "    Check inputs omit %s, including %q\n", plural(len(c.Missing), "file"), c.Missing[0])
		case len(c.Outside) > 0:
			fmt.Fprintf(w, "    Review %s outside dependencies, including %q\n", plural(len(c.Outside), "changed file"), c.Outside[0])
		default:
			fmt.Fprintln(w, "    All reported inputs included.")
		}
	}
	fmt.Fprintln(w, "Use -json for details. Keep inputs the driver cannot see, including files read at runtime.")
}
