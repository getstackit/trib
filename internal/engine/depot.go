package engine

import (
	"os"
	"os/exec"
	"slices"
	"time"

	"github.com/getstackit/trib/internal/depot"
)

// Only a worker in a kept checkout can issue a grant. A clean retry,
// draft check, step or check with secrets must never use earlier output.
func (l *Local) depotAccess(job CheckJob) (string, string) {
	if l.numbers == nil || job.Forget || !slices.Contains(job.Env, depot.Address) {
		return "", ""
	}
	address := os.Getenv(depot.Address)
	if address == "" {
		return "", ""
	}
	tree, err := l.repo.tree(job.Commit)
	if err != nil {
		return "", ""
	}
	scope := os.Getenv(WorkPasswordVariable) + "\x00" + l.project + "\x00" + tree + "\x00" + job.Since
	return depot.Access(address, os.Getenv(depot.Password), scope)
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
