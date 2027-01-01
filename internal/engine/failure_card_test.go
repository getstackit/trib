package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/getstackit/trib/internal/protocol"
)

func TestFailureCardOfResubmittedWork(t *testing.T) {
	a, b := healing(t, talks)
	a.work("topic", "broken", "")
	a.by = Makers{Person: "Ann", Agents: []Agent{{"codex", "seven"}}}
	head := a.git("rev-parse", "HEAD")
	var last RequestID
	for _, only := range []string{"topic", head[:8]} {
		a.handOver()
		b.mustTick()
		e, err := a.Explain(t.Context(), "main", only)
		if err != nil {
			t.Fatal(err)
		}
		got := e.Cards()
		if len(got) != 1 {
			t.Fatalf("cards for %q: %+v", only, got)
		}
		c := got[0]
		want := RequestID(a.atRemote(protocol.RequestPrefix("main") + "topic"))
		if c.Request != want || c.Request == last || c.Commit != head || c.Branch != "topic" ||
			c.Owner != "Ann" || c.Agent != "codex" || c.Session != "seven" ||
			c.Version != 1 || c.Kind != "handed-back" || c.Reason != ReasonCheckFailed || c.Check != "good" ||
			c.Why == "" || c.Next != landIt || c.Truncated || !strings.Contains(c.Output, "it is broken") ||
			len(c.Reproduce) == 0 || !slices.Equal(c.Reproduce, e.Breaks[0].Reproduce) {
			t.Fatalf("card for %q = %+v, want handover %s of %s (previous %s)", only, c, want, head, last)
		}
		last = c.Request
	}
}

func TestFailureCardKeepsCheckoutError(t *testing.T) {
	progress := strings.Repeat("Updating files:  50% (10/20)\rFiltering content:  70% (7/10)\n", 200)
	const why = "fast can't be checked: checking out 12345678"
	const failure = "fatal: archive.zip: smudge filter lfs failed"
	for _, noise := range []string{progress, strings.Repeat("noise\n", 1000)} {
		c := Break{Kind: "stuck", Why: why + "\n" + noise + failure, Output: progress + failure}.Card()
		data, _ := json.Marshal(c)
		if len(data) > cardLimit || !c.Truncated || !strings.HasPrefix(c.Why, why) || !strings.HasSuffix(c.Why, failure) ||
			!strings.HasSuffix(c.Output, failure) || strings.Contains(c.Output+c.Why, "Filtering content") {
			t.Fatalf("got %s", data)
		}
	}
}

func TestFailureCardFitsAfterEscaping(t *testing.T) {
	b := Break{Kind: "broken", Stage: "fast", Commit: strings.Repeat("1", 40), Why: strings.Repeat("<📦>", 1000),
		Checks: []BrokenCheck{{Name: "test", Tests: []string{"TestOne", "TestTwo"}}},
		Output: strings.Repeat("📦\x01&", 1000) + "end", Next: landIt, Reproduce: []string{"prepare", strings.Repeat("echo ", 500)}}
	c := b.Card()
	data, err := json.Marshal(c)
	if err != nil || len(data) > 2048 || !c.Truncated || c.Test != "TestOne" || !strings.HasSuffix(c.Output, "end") ||
		c.Reproduce != nil || c.Next != landIt || !utf8.ValidString(c.Output+c.Why) || !strings.HasPrefix(b.Why, c.Why) {
		t.Fatalf("card (%d bytes): %s, %v", len(data), data, err)
	}
	if data, err := json.Marshal(new(Explanation).Cards()); err != nil || string(data) != "[]" {
		t.Fatalf("no cards: %s, %v", data, err)
	}
}
