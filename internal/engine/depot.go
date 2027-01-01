package engine

import (
	"os"
	"slices"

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
