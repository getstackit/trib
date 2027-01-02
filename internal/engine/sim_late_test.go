package engine

import (
	"testing"
	"time"
)

// Both watchers can confirm the same running deployment. One publishes
// first, and a new promotion (possibly a rollback) wins before the other
// publishes. A stale completion must not move even the environment tag.
func TestDelayedDeployment(t *testing.T) {
	for _, kind := range []string{"rollback", "promotion", "hotfix"} {
		t.Run(kind, func(t *testing.T) {
			a, b, _, _, first := withDeploys(t)
			ctx := t.Context()
			b.events = asWatch(b, 0)
			p := &promoter{Trib: b.Trib, branch: "main"}
			next := a.git("rev-parse", first+"^")
			if kind != "rollback" {
				parent := first
				if kind == "hotfix" {
					parent = next
				}
				next = a.git("commit-tree", "HEAD^{tree}", "-p", parent, "-m", kind)
				a.git("push", "-q", "origin", next+":refs/heads/main-"+kind)
			}
			requireRecovery(t, b.repo.fetch(ctx, "main"))
			b.git("fetch", "-q", "origin", next)
			cfg, err := b.repo.config(first)
			requireRecovery(t, err)
			stage, err := cfg.Stage("production")
			requireRecovery(t, err)
			active := Promotion{ID: "first", Commit: first, State: PromotionStateDeploying, Accepted: time.Now().UTC()}
			current := PromotionReport{Past: []Promotion{active}}
			requireRecovery(t, p.report(ctx, stage, &current))
			stale, err := b.repo.promotions(stage.Name)
			requireRecovery(t, err)
			active.end(PromotionStateDone, "", time.Now().UTC())
			requireRecovery(t, p.keep(ctx, stage, &current, active))
			other := Promotion{ID: "second", Commit: next, State: PromotionStateDeploying, Accepted: time.Now().UTC()}
			current.Past = append([]Promotion{other}, current.Past...)
			if kind == "hotfix" {
				current.Hotfix = next
			}
			requireRecovery(t, p.report(ctx, stage, &current))
			other.end(PromotionStateDone, "", time.Now().UTC())
			requireRecovery(t, p.keep(ctx, stage, &current, other))
			if err := p.keep(ctx, stage, &stale, active); err == nil {
				t.Fatal("accepted superseded report")
			}
			if got := a.shared(stage.EnvironmentTag()); got != next {
				t.Fatalf("late completion moved environment to %s, want %s", got, next)
			}
			requireRecovery(t, a.repo.fetch(ctx, "main"))
			final, err := a.repo.promotions(stage.Name)
			requireRecovery(t, err)
			if final.revision != current.revision {
				t.Fatal("stale report replaced the newer decision")
			}
		})
	}
}
