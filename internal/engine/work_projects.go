package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/getstackit/trib/internal/config"
)

// ProjectsPath is where a trib host tells a worker which projects have work for it. A trib watch
// has only one, and doesn't know this path.
const ProjectsPath = "/work/projects"

// projectsEvery is how often a worker asks for them.
const projectsEvery = 15 * time.Second

// crew works for every project that the other side has, and shares this machine between them.
type crew struct {
	*workshop // for a trib watch, which has one project
	bench     *bench
	every     time.Duration
	at        map[string]context.CancelFunc // stops working for a project, once its jobs are done
	missed    string                        // the last warning about projects that aren't there
	wg        sync.WaitGroup
}

// run works for the projects that there are until ctx is cancelled, or takes no more work once
// closing is.
func (c *crew) run(ctx, closing context.Context) {
	defer c.wg.Wait()
	closing, stop := context.WithCancel(closing)
	defer stop()
	defer context.AfterFunc(ctx, stop)()
	wait := time.Second
	for closing.Err() == nil {
		names, err := c.projects(closing)
		if closing.Err() != nil {
			return
		}
		if err != nil {
			// It goes on with those that it has.
			c.logger.Warn("Can't get projects", "event", "worker.retry", "worker", c.offer.Name, "error", err, "retry_ms", wait.Milliseconds(),
				linef("trib: can't get work: %v\nretrying in %s", err, wait))
			pause(closing, wait)
			wait = min(wait*2, 10*time.Second)
			continue
		}
		wait = time.Second
		c.unknown(names)
		for name, finish := range c.at {
			if !slices.Contains(names, name) {
				finish()
				delete(c.at, name)
			}
		}
		for _, name := range names {
			if c.at[name] != nil {
				continue
			}
			w, err := c.shop(name)
			if err != nil {
				c.logger.Error("Can't work for project", "event", "worker.project.error", "project", name, "error", err,
					linef("trib: can't work for %s: %v", name, err))
				continue
			}
			if name != "" {
				c.logger.Info("Working for project", "event", "worker.project", "worker", c.offer.Name, "project", name, linef("works for %s", name))
			}
			until, finish := context.WithCancel(closing)
			c.at[name] = finish
			c.wg.Go(func() {
				defer finish()
				w.run(ctx, until)
			})
		}
		pause(closing, c.every)
	}
}

// unknown warns once about limits for projects that aren't there, since a wrong name would
// otherwise do nothing without a word.
func (c *crew) unknown(names []string) {
	var missing []string
	for _, name := range slices.Concat(slices.Collect(maps.Keys(c.bench.mostOf)), slices.Collect(maps.Keys(c.bench.alone))) {
		if !slices.Contains(names, name) {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	missing = slices.Compact(missing)
	all := strings.Join(missing, ", ")
	if all != "" && all != c.missed {
		c.logger.Warn("Limits for unknown projects", "event", "worker.projects.unknown", "worker", c.offer.Name, "projects", missing,
			linef("trib: this worker has limits for projects that aren't there: %s", all))
	}
	c.missed = all
}

// projects asks which there are. A trib watch has a single one, without a name.
func (c *crew) projects(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, nextWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+ProjectsPath, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("trib-work", c.password)
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return []string{""}, nil
	case http.StatusOK:
		names := []string{}
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&names); err != nil {
			return nil, err
		}
		for _, name := range names {
			if !config.ValidName(name) { // it becomes a folder here
				return nil, fmt.Errorf("%q isn't the name of a project", name)
			}
		}
		return names, nil
	}
	said, _ := io.ReadAll(io.LimitReader(res.Body, 200))
	return nil, fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(said)))
}

// shop is where this worker does the jobs of a project. Each has a repository of its own and,
// with -check-user, a user of its own, so that its checks can't reach another project's files.
func (c *crew) shop(name string) (*workshop, error) {
	w := &workshop{Trib: c.Trib, client: c.client, callFor: c.callFor, beat: c.beat, speak: c.speak, password: c.password,
		base: c.base, offer: c.offer, bench: c.bench, group: c.group}
	if name == "" {
		return w, nil
	}
	w.project = name
	w.base += "/p/" + url.PathEscape(name)
	dirs, ok := c.repo.gitDirs()
	if !ok {
		return nil, errors.New("there is no repository here")
	}
	dir := filepath.Join(dirs.Common, "trib", "projects", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if _, err := (Repo{Dir: dir}).run("init", "--quiet", "."); err != nil {
		return nil, err
	}
	repo := Repo{Dir: dir}
	own := *c.backend.(*Local)
	own.project = name
	if own.as != nil {
		as, err := own.as.forProject(name)
		if err != nil {
			return nil, err
		}
		if err := as.closeTo(dir); err != nil {
			return nil, err
		}
		own.as = as
	}
	w.offer.Secrets = own.policy.names(name)
	w.offer.CheckSecrets = own.policy.checkNames(name)
	own.repo, own.trees, own.first = repo, new(sync.Mutex), newDemand()
	w.Trib = newTrib(repo, &own, c.out)
	w.logger = w.logger.With(slog.String("project", name))
	return w, nil
}
