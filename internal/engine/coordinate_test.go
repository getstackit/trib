package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/internal/protocol"
)

func advertiseCoordination(t *testing.T, b *fixture) {
	t.Helper()
	if err := b.repo.publish(t.Context(), protocol.Workers+"main", asJSON(t, Worker{Updated: time.Now(), Capabilities: capabilities(true, false)}), true); err != nil {
		t.Fatal(err)
	}
}

func TestClientCoordination(t *testing.T) {
	a, b := twoMachines(t)
	a.work("api", "one", "")
	opts := LandOptions{Wait: WaitOptions{NoWait: true}, Scope: "cart"}
	if err := a.Land(t.Context(), "main", opts); err == nil || !strings.Contains(err.Error(), "request-scopes") {
		t.Fatal(err)
	}
	advertiseCoordination(t, b)
	if err := a.Land(t.Context(), "main", opts); err != nil {
		t.Fatal(err)
	}
	a.work("web", "two", "")
	if err := a.StartScoped(t.Context(), "main", "add web", "cart"); err != nil {
		t.Fatal(err)
	}
	opts.Scope = ""
	for _, name := range []string{"web", "unknown", "--bad"} {
		opts.After = name
		if err := a.Land(t.Context(), "main", opts); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	opts.After = "api"
	if err := a.Land(t.Context(), "main", opts); err != nil {
		t.Fatal(err)
	}
	opts.After = ""
	a.handOver()
	q := a.queued()
	if len(q.Requests) != 2 {
		t.Fatal(q.Requests)
	}
	for _, r := range q.Requests {
		if r.Scope != "cart" || r.Branch == "web" && r.After == "" {
			t.Fatal(r)
		}
	}
	a.git("switch", "api")
	opts.After = "web"
	if err := a.Land(t.Context(), "main", opts); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal(err)
	}
	b.mustTick()
	if q = a.queued(); len(q.Requests) != 1 || q.Requests[0].Branch != "web" {
		t.Fatal(q.Requests)
	}
	b.mustTick()
	if q = a.queued(); len(q.Landed) != 2 || q.Landed[0].Scope != "cart" {
		t.Fatalf("%+v", q)
	}
}
