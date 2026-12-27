package engine

import (
	"context"
	"testing"
)

func TestTheWatcherSaysWhatTheForgeRefuses(t *testing.T) {
	a, b := withForge(t, "")
	b.git("fetch", "-q", "origin")
	// The test adapter answers every question from that file.
	b.answers("pulls", `{"obstacles": [{"what": "a ruleset", "refuses": true}]}`)
	l := lander{Trib: b.Trib, branch: "main"}
	stop := l.reportWorker(context.Background(), true)
	defer stop()
	eventually(t, "the obstacle", func() bool {
		w := a.queued().Worker
		return w != nil && w.Forge != nil && len(w.Forge.Obstacles) == 1 && w.Forge.Obstacles[0].Refuses
	})
}
