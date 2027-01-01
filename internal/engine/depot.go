package engine

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"miren.dev/proof/constrain"

	"github.com/getstackit/trib/internal/depot"
)

// Only a worker in a kept checkout can issue a grant. A clean retry,
// draft check, step or check with secrets must never use earlier output.
func canUseDepot(worker, keep, forget, disabled, secrets bool) bool {
	constrain.Ensures(func(grant bool) bool {
		return !grant || (worker && keep && !forget && !disabled && !secrets)
	})
	if !worker || !keep || forget || disabled || secrets {
		return false
	}
	return true
}

func (attempt *Job) configureDepot(l *Local, job CheckJob) {
	if !canUseDepot(l.numbers != nil, job.Keep, job.Forget, job.NoDepot, len(job.Secrets) != 0) {
		return
	}
	address := os.Getenv(depot.Address)
	if address == "" {
		return
	}
	var programs []string
	if !slices.Contains(job.Env, depot.Address) && !strings.HasPrefix(strings.TrimSpace(job.Command), "trib depot build ") {
		if l.packRunner == "" {
			return
		}
		programs = depot.Programs(job.Packs)
		if len(programs) == 0 {
			return
		}
	}
	tree, err := l.repo.tree(job.Commit)
	if err != nil {
		return
	}
	scope := os.Getenv(WorkPasswordVariable) + "\x00" + l.project + "\x00" + tree + "\x00" + job.Since
	attempt.depotAddress, attempt.depotToken = depot.Access(address, os.Getenv(depot.Password), scope)
	if attempt.depotToken != "" {
		attempt.packPrograms = programs
		// Keep incremental snapshots apart from exact build outputs.
		// Each version is immutable. Only a successful check can become a seed.
		if len(programs) > 0 {
			settings := Check{Run: job.Command, Files: job.Files, Env: job.Env, Packs: job.Packs}
			prefix := strings.Join([]string{"pack-v1", os.Getenv(WorkPasswordVariable), l.project, string(job.Check), settings.Asks(), job.Since, ""}, "\x00")
			token := func(commit string) string {
				_, grant := depot.Access(address, os.Getenv(depot.Password), prefix+commit)
				return grant
			}
			attempt.packToken = token(job.Commit)
			// Immutable content can cross commits within one check's invalidation epoch.
			// Keep the grant separate from manifests and exact build outputs.
			_, attempt.blobToken = depot.Access(address, os.Getenv(depot.Password), "parts-v1\x00"+prefix)
			if job.previous != "" && job.previous != job.Commit {
				attempt.previousToken = token(job.previous)
			}
		}
	}
}

type DepotActivity = depot.Activity

type DepotCheck struct {
	Time   time.Time       `json:"time"`
	Check  string          `json:"check"`
	Stage  string          `json:"stage"`
	Builds []DepotActivity `json:"builds"`
}

func depotChecks(events []Event) []DepotCheck {
	var recent []DepotCheck
	for i := len(events) - 1; i >= 0 && len(recent) < 64; i-- {
		e := &events[i]
		if len(e.Depot) != 0 && e.Kind.ranCheck() {
			recent = append(recent, DepotCheck{e.Time, e.Check, e.Stage, e.Depot})
		}
	}
	return recent
}

func (l *Local) depotReport(cmd *exec.Cmd, temp string, res *Result) func() {
	f, err := os.CreateTemp(temp, "depot-")
	if err != nil {
		return func() {}
	}
	if l.as != nil {
		err = f.Chown(l.as.uid, l.as.gid)
	}
	if err == nil {
		cmd.Env = append(cmd.Env, depot.Report+"="+f.Name())
	}
	return func() {
		defer f.Close()
		defer os.Remove(f.Name())
		res.Depot = depot.Read(f)
	}
}
