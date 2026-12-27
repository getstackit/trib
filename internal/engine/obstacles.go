package engine

import (
	"context"
	"time"

	"github.com/getstackit/trib/adapter"
)

// ForgeObstacles is what the forge has against landing with the watcher's login. Only the
// watcher can find that out, because people and agents have others.
type ForgeObstacles struct {
	Obstacles []adapter.Obstacle `json:"obstacles,omitempty"`
	Error     string             `json:"error,omitempty"` // why it isn't known
}

const (
	obstaclesAfter     = time.Hour
	obstaclesSoonAfter = 10 * time.Minute // while something is in the way, since somebody may be at it
)

// askForge keeps the report up to date. It only warns: trib tries to land whatever it hears.
func (w *workerReporter) askForge(ctx context.Context, repo Repo, branch string) {
	for {
		found := repo.obstacles(ctx, branch)
		if ctx.Err() != nil {
			return
		}
		w.mu.Lock()
		w.forge = found
		w.mu.Unlock()
		w.changed()
		wait := obstaclesAfter
		if found == nil || found.Error != "" || len(found.Obstacles) > 0 {
			wait = obstaclesSoonAfter
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// obstacles returns nil for a project without a forge.
func (r Repo) obstacles(ctx context.Context, branch string) *ForgeObstacles {
	head, err := r.newest(branch)
	if err != nil {
		return nil
	}
	c, err := r.config(head)
	if err != nil || c.Adapters.Forge == "" {
		return nil
	}
	var answer adapter.ObstaclesAnswer
	if err := r.askAdapter(ctx, "trib-forge-"+c.Adapters.Forge, adapter.ObstaclesRequest{Version: adapter.Version, Ask: "obstacles", Remote: remoteName, Target: branch}, &answer); err != nil {
		return &ForgeObstacles{Error: err.Error()}
	}
	return &ForgeObstacles{Obstacles: answer.Obstacles}
}
