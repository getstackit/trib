package host

import (
	"context"
	"net/http"
)

func (h *Host) ForWorkers() http.Handler { return h.forWorkers() }

const SettingsFile = settingsFile

func (h *Host) Within() string { return h.within }

func (h *Host) OpenPeople(ctx context.Context) error { return h.openPeople(ctx) }

func (h *Host) Clone(name string) string { return h.clone(name) }

func (p Project) Validate() error { return p.validate() }

// At gives where the page of a project listens, and what is wrong.
func (h *Host) At(name string) (page, problem string) {
	page, _, problem = h.runner(name).at()
	return page, problem
}

// Environment is what the programs of a project without a connection get.
func (h *Host) Environment(name string) []string {
	return h.environment(Project{Name: name}, nil, false)
}

func (h *Host) ProjectEnvironment(p Project, watch bool) []string {
	return h.environment(p, nil, watch)
}

// LoginFile has the password that a project got.
func (h *Host) LoginFile(name string) string { return h.loginFile(name) }
