package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/getstackit/trib/internal/config"
	"github.com/getstackit/trib/internal/engine"
	"github.com/getstackit/trib/internal/httpx"
)

type workerPool struct {
	Name       string   `json:"name"`
	Projects   []string `json:"projects"` // exact name=address pairs from TRIB_PROJECTS
	Password   string   `json:"password"`
	ChecksOnly bool     `json:"checks_only"`
}

func (pool workerPool) allows(p Project) bool {
	return pool.Projects == nil || slices.Contains(pool.Projects, p.Name+"="+p.URL)
}

// The pool without its own password uses TRIB_WORK_PASSWORD and the existing scaler.
// Never include the input or a decoder error in a log. Either may contain a password.
func (o Options) workerPools() ([]workerPool, error) {
	const key = engine.WorkPoolsVariable
	if o.WorkPools == "" {
		return nil, nil
	}
	if o.Watching == nil {
		return nil, fmt.Errorf("%s needs -watch", key)
	}
	var pools []workerPool
	d := json.NewDecoder(strings.NewReader(o.WorkPools))
	d.DisallowUnknownFields()
	if d.Decode(&pools) != nil || d.Decode(new(any)) != io.EOF || len(pools) == 0 {
		return nil, fmt.Errorf("%s needs a JSON array of worker pools", key)
	}
	names, projects, passwords := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i := range pools {
		pool := &pools[i]
		if !config.ValidName(pool.Name) || names[pool.Name] || len(pool.Projects) == 0 {
			return nil, fmt.Errorf("%s needs a unique name and projects for each pool", key)
		}
		names[pool.Name] = true
		for _, pair := range pool.Projects {
			name, url, _ := strings.Cut(pair, "=")
			p := Project{Name: name, URL: url}
			if p.validate() != nil || projects[name] {
				return nil, fmt.Errorf("%s needs each project once as name=address", key)
			}
			projects[name] = true
		}
		switch pool.Password {
		case "":
			pool.Password = o.PoolPassword
		case o.PoolPassword:
			return nil, fmt.Errorf("%s must leave out the password of the pool that uses %s", key, engine.WorkPasswordVariable)
		}
		if err := httpx.CheckPassword(pool.Password, key); err != nil {
			return nil, err
		}
		if passwords[pool.Password] || pool.Password == o.Password || pool.Password == o.Watching.PagePassword {
			return nil, errors.New("give the page and each worker pool different passwords")
		}
		passwords[pool.Password] = true
	}
	if !passwords[o.PoolPassword] {
		return nil, fmt.Errorf("%s needs one pool without a password to use %s", key, engine.WorkPasswordVariable)
	}
	return pools, nil
}

// Only hosts without explicit pools have a password for every project.
func (h *Host) poolFor(given string) (workerPool, bool) {
	if len(h.pools) == 0 {
		return workerPool{}, h.PoolPassword != "" && httpx.SameSecret(given, h.PoolPassword)
	}
	for _, pool := range h.pools {
		if httpx.SameSecret(given, pool.Password) {
			return pool, true
		}
	}
	return workerPool{}, false
}
