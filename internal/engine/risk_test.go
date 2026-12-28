package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
)

// risky makes main ask a hook about risk, and hands over a file on a branch each.
func risky(t *testing.T, hook string, files ...string) (a, b *fixture) {
	a, b = twoMachines(t)
	a.write("trib.yaml", strings.ReplaceAll(talks, "LOG", a.log)+"hooks:\n  risk: "+hook+"\n")
	a.git("commit", "-q", "-am", "ask about risk")
	a.git("push", "-q", "origin", "main")
	for _, file := range files {
		a.work("add-"+file, file, "1\n")
		a.handOver()
	}
	return a, b
}

func TestRiskyWorkIsTestedByItself(t *testing.T) {
	a, b := risky(t, "risk", "one", "pay", "two", "three", "bad")
	// Work can land between two snapshots. Hold the checks until
	// the other machine sees the risk on the pending request.
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	b.backend = raceBackend{b.backend, func() { <-release }}
	stop := b.watch()
	defer stop()
	defer resume()
	eventually(t, "the queue shows the risk", func() bool {
		for _, q := range a.queued().Requests {
			if q.Branch == "add-pay" && q.Risk != nil {
				return q.Risk.String() == "risk: high, it is about money (tested by itself)"
			}
		}
		return false
	})
	resume()
	patiently(t, "all of it lands", func() bool {
		return strings.Count(a.remote("ls-tree", "-r", "--name-only", "main"), "\n") >= 5
	})
	for line := range strings.SplitSeq(b.said(), "\n") {
		if strings.Contains(line, " together (") && strings.Contains(line, "add-pay") {
			t.Error(line)
		}
	}
	// It hears of each commit once.
	data, _ := os.ReadFile(filepath.Join(b.repo.Dir, ".git", "asked"))
	if asked := strings.Fields(string(data)); len(asked) != 5 || len(slices.Compact(slices.Sorted(slices.Values(asked)))) != 5 {
		t.Errorf("asked about %v", asked)
	}
}

func TestWorkLandsWithoutAnAnswerAboutRisk(t *testing.T) {
	for hook, says := range map[string]string{
		"absent": "trib-hook-absent isn't installed",
		"wrong":  `it has no "work"`,
	} {
		t.Run(hook, func(t *testing.T) {
			a, b := risky(t, hook, "one", "two")
			stop := b.watch()
			defer stop()
			patiently(t, "it lands", func() bool {
				return strings.Count(a.remote("ls-tree", "-r", "--name-only", "main"), "\n") >= 2
			})
			if n := strings.Count(b.said(), says); n != 1 {
				t.Errorf("said %q %d times:\n%s", says, n, b.said())
			}
		})
	}
}

// The hook hears who reviewed what, and again once somebody has.
func TestTheRiskHookHearsOfReviews(t *testing.T) {
	a, b := withForge(t, "hooks: {risk: reviews}\n")
	// The answer comes to the watcher that asked, so it is the same one throughout.
	watcher := &lander{Trib: newTrib(b.repo, b.backend, b.out), branch: "main"}
	turn := func() {
		t.Helper()
		ref, _, err := watcher.sync(t.Context(), "main")
		if err != nil {
			t.Fatal(err)
		}
		watcher.askPulls = asking{}
		if err := watcher.nextSettled(t.Context(), ref); err != nil {
			t.Fatal(err)
		}
	}
	settle := func(level string) {
		t.Helper()
		eventually(t, "the risk is "+level, func() bool {
			turn()
			q := a.queued()
			return len(q.Requests) == 1 && q.Requests[0].Risk != nil && q.Requests[0].Risk.Level == level
		})
	}
	asked := func() []adapter.RiskWork {
		t.Helper()
		data, _ := os.ReadFile(filepath.Join(b.repo.Dir, ".git", "asked-reviews"))
		var all []adapter.RiskWork
		for line := range strings.Lines(string(data)) {
			var in adapter.RiskRequest
			if err := json.Unmarshal([]byte(line), &in); err != nil {
				t.Fatal(err)
			}
			all = append(all, in.Work...)
		}
		return all
	}
	a.onTop("work", "origin/main", "one")
	a.handOver()
	tip := a.git("rev-parse", "work")
	b.pulls(adapter.Pull{Branch: "work", Author: "kim"})
	settle("none")
	turn()
	if n := len(asked()); n != 1 {
		t.Errorf("asked %d times though nothing changed", n)
	}
	own := approved(tip)
	own[0].By = "kim"
	b.pulls(adapter.Pull{Branch: "work", Author: "kim", Into: "elsewhere", Reviews: own})
	settle("own")
	b.pulls(adapter.Pull{Branch: "work", Author: "kim", Into: "elsewhere", Reviews: append(own, approved(tip)...)})
	settle("reviewed")

	all := asked()
	if len(all) != 3 {
		t.Fatalf("asked %d times, want 3", len(all))
	}
	want := []adapter.RiskPull{{Number: 1, URL: "https://forge.example/work", By: "kim", Approved: []string{"kim", "ann"}}}
	if last := all[2]; last.Review != "reviewed" || last.Queued != "person" || len(last.Agents) != 0 || !reflect.DeepEqual(last.Pulls, want) {
		t.Errorf("told %+v, want %+v", last, want)
	}
}

func TestWhoQueuedWork(t *testing.T) {
	for want, q := range map[string]Request{
		"person": {}, "agent": {handedBy: Makers{Agents: []Agent{{Name: "codex"}}}}, "": {autoPull: 3},
	} {
		if got := q.queuedBy(); got != want {
			t.Errorf("%+v is queued by %q, want %q", q, got, want)
		}
	}
}

func TestReviewsThatTheForgeCannotTellAreNoNews(t *testing.T) {
	if (reviewed{}).changed("reviewed #1 ann") {
		t.Error("no answer isn't a change")
	}
	if v := (reviewed{review: notReviewed}); !v.changed("") || v.changed(v.String()) {
		t.Error("it hears of each state once")
	}
}

func TestSlowRiskHookHoldsWorkUpOnlyBriefly(t *testing.T) {
	r := risks{found: make(chan riskAnswer), began: time.Now(), about: map[string]string{"a": ""}}
	if !r.pending(Request{SHA: "a"}) || r.pending(Request{SHA: "b"}) {
		t.Error("only what it is asked about waits")
	}
	if r.began = time.Now().Add(-riskGrace); r.pending(Request{SHA: "a"}) {
		t.Error("it waits too long")
	}
}

func TestRiskyWorkGetsAGroupOfItsOwn(t *testing.T) {
	_, b, g, waiting := grouping(t, plain, "a", "b", "c")
	g.report.Risks = map[string]Risk{waiting[1].SHA: {Level: "high", Alone: true}}
	head := b.git("rev-parse", "origin/main")
	var err error
	var groups []string
	for len(waiting) > 0 && err == nil {
		var m merging
		if m, waiting, err = g.fill(merging{lander: g.lander, head: head}, waiting); err == nil {
			var names []string
			for _, q := range m.merges.requests() {
				names = append(names, q.Branch)
			}
			groups = append(groups, strings.Join(names, " "))
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(groups, ", "); got != "work-0 work-2, work-1" {
		t.Errorf("groups are %s", got)
	}
}
