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

// watcher returns one that is the same for each turn, since the hook's answer comes to the one that
// asked. It asks the forge each time.
func (f *fixture) watcher() (l *lander, turn func()) {
	l = &lander{Trib: newTrib(f.repo, f.backend, f.out), branch: "main"}
	return l, func() {
		f.t.Helper()
		ref, _, err := l.sync(f.t.Context(), "main")
		if err != nil {
			f.t.Fatal(err)
		}
		l.askPulls = asking{}
		if err := l.nextSettled(f.t.Context(), ref); err != nil {
			f.t.Fatal(err)
		}
	}
}

func TestRiskSeesMergeResolutions(t *testing.T) {
	a, _ := twoMachines(t)
	a.work("left", "one", "left")
	a.work("right", "two", "right")
	a.git("merge", "--no-commit", "left")
	a.write("trib.yaml", a.git("show", "origin/main:trib.yaml")+"\n# resolution\n")
	a.git("commit", "-qm", "resolve")
	tip := a.git("rev-parse", "HEAD")
	got, err := a.repo.changes(a.git("rev-parse", "origin/main"), []Request{{SHA: tip}})
	if err != nil || !slices.Equal(got[tip], []string{"one", "trib.yaml", "two"}) {
		t.Fatalf("changes = %v, %v", got, err)
	}
}

func TestPolicyFollowsTheTarget(t *testing.T) {
	a, b := withForge(t, "hooks: {risk: {use: policy, required: true}}\n")
	buildAdapter(t, "trib-hook-policy", "trib-hook-policy")
	changeRule := func(file string) {
		a.write(".trib/risk.yaml", "rules: [{files: ["+file+"], review: required}]\n")
		a.recordStaged("review " + file)
		a.git("push", "-q", "origin", "main")
	}
	changeRule("other")
	a.work("work", "pay", "edit")
	a.handOver()
	l, turn := b.watcher()
	turn()
	select {
	case <-l.risk.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the first hook did not answer")
	}
	a.git("switch", "-q", "main")
	changeRule("pay")
	eventually(t, "the new rule holds work even with an earlier answer in flight", func() bool {
		turn()
		q := a.queued().Requests
		return len(q) == 1 && strings.Contains(q[0].Why, "pay needs approval")
	})
	a.wantLanded("")
	changeRule("other")
	eventually(t, "the cached hold expires when the policy changes", func() bool {
		turn()
		return a.landed() == "work"
	})
}

func TestPolicyRequiresApprovalOfTheTip(t *testing.T) {
	a, b := withForge(t, "hooks: {risk: {use: policy, required: true}}\n")
	buildAdapter(t, "trib-hook-policy", "trib-hook-policy")
	a.write(".trib/risk.yaml", "rules: [{files: [trib.yaml], review: required}]\n")
	a.recordStaged("require review")
	a.git("push", "-q", "origin", "main")
	a.onTop("parent", "origin/main", "one")
	a.git("push", "-q", "origin", "parent")
	a.branchOff("work", "parent")
	a.write("trib.yaml", a.git("show", "origin/main:trib.yaml")+"\n# edit\n")
	a.write(".trib/risk.yaml", "rules: [{files: [other], review: required}]\n")
	a.recordStaged("change config and policy together")
	trial, err := a.TryRisk(t.Context(), "main", RiskTrial{})
	if err != nil || !strings.Contains(trial.Held, "trib.yaml") {
		t.Fatalf("trial = %+v, %v", trial, err)
	}
	a.handOver()
	parent := adapter.Pull{Branch: "parent", Author: "kim", Reviews: approved(a.git("rev-parse", "parent"))}
	b.pulls(parent)
	_, turn := b.watcher()
	eventually(t, "the target policy holds the new change despite the parent approval", func() bool {
		turn()
		q := a.queued()
		return len(q.Requests) == 1 && q.Requests[0].State == "held" && strings.Contains(q.Requests[0].Why, "trib.yaml")
	})
	b.pulls(parent, adapter.Pull{Branch: "work", Author: "ann", Reviews: approved(a.git("rev-parse", "work"))})
	eventually(t, "the author's explicit approval lets it land", func() bool { turn(); return a.landed() == "work" })
}

// The hook decides whose approval counts, and trib holds the work until it is content.
func TestTheRiskHookHoldsWorkForAnApproval(t *testing.T) {
	a, b := withForge(t, "hooks: {risk: gate}\n")
	_, turn := b.watcher()
	held := func(reason Reason) {
		t.Helper()
		eventually(t, "it is held for "+string(reason), func() bool {
			turn()
			q := a.queued()
			return len(q.Requests) == 1 && q.Requests[0].State == "held" && q.Requests[0].Reason == reason &&
				strings.Contains(q.Requests[0].Why, "needs somebody else")
		})
		for range 3 {
			turn()
		}
		a.wantLanded("")
	}
	a.onTop("work", "origin/main", "one")
	a.handOver()
	held(ReasonNeedsPull)
	own := approved(a.git("rev-parse", "work"))
	own[0].By = "kim"
	b.pulls(adapter.Pull{Branch: "work", Author: "kim", Reviews: own})
	held(ReasonNeedsApproval)
	b.pulls(adapter.Pull{Branch: "work", Author: "kim", Reviews: append(own, approved(own[0].Commit)...)})
	eventually(t, "it lands", func() bool { turn(); return a.landed() == "work" })
}

// Without an answer that a project requires, nothing lands, however long it takes.
func TestWorkWaitsForARequiredAnswer(t *testing.T) {
	a, b := withForge(t, "hooks: {risk: {use: gate, required: true}}\n")
	gate := filepath.Join(b.repo.Dir, ".git")
	a.onTop("work", "origin/main", "one")
	a.handOver()
	b.pulls(adapter.Pull{Branch: "work", Author: "kim", Reviews: approved(a.git("rev-parse", "work"))})
	l, turn := b.watcher()
	for file, why := range map[string]string{"broken-gate": "no rules here", "silent-gate": "said nothing about this"} {
		if err := os.WriteFile(filepath.Join(gate, file), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		l.risk = risks{done: l.risk.done}
		eventually(t, "it is held: "+why, func() bool {
			turn()
			q := a.queued()
			return len(q.Requests) == 1 && q.Requests[0].Reason == ReasonRiskUnknown && strings.Contains(q.Requests[0].Why, why)
		})
		for range 3 {
			turn()
		}
		a.wantLanded("")
		if err := os.Remove(filepath.Join(gate, file)); err != nil {
			t.Fatal(err)
		}
	}
	if !(&risks{must: true, found: make(chan riskAnswer), about: map[string]string{"a": ""}}).pending(Request{SHA: "a"}) {
		t.Error("it goes on without the answer after a while")
	}
	l.risk.again, l.risk.asked = time.Time{}, nil
	eventually(t, "it lands", func() bool { turn(); return a.landed() == "work" })
}

func TestSwitchingRiskHooks(t *testing.T) {
	for _, old := range []struct{ name, hook, prior string }{
		{"unread answer", "risk", ""},
		{"unread empty answer", "gate", ""},
		{"retry after failure", "absent", "trib-hook-absent isn't installed"},
	} {
		t.Run(old.name, func(t *testing.T) {
			a, b := risky(t, "{use: "+old.hook+", required: true}", "pay")
			if old.hook == "gate" {
				b.answers("silent-gate", "")
			}
			l, turn := b.watcher()
			turn()
			select {
			case <-l.risk.done:
			case <-time.After(5 * time.Second):
				t.Fatal("the first hook did not answer")
			}
			if old.prior != "" {
				turn()
				a.wantState("held", old.prior)
			}
			a.git("switch", "-q", "main")
			a.write("trib.yaml", strings.ReplaceAll(talks, "LOG", a.log)+"hooks: {risk: {use: careful, required: true}}\n")
			a.git("commit", "-qam", "require a different risk hook")
			a.git("push", "-q", "origin", "main")
			turn()
			a.wantLanded("")
			eventually(t, "the new hook holds the work for approval", func() bool {
				turn()
				q := a.queued().Requests
				return len(q) == 1 && strings.Contains(q[0].Why, "the risk hook holds it: it is about money")
			})
		})
	}
}

// Work that could land while other checks run is asked about first.
func TestNothingOvertakesPastTheRiskHook(t *testing.T) {
	a, b := twoMachines(t)
	a.withParts(parts + "hooks: {risk: careful}\n")
	a.git("push", "-q", "origin", "main")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	a.work("web", "web/one", "")
	a.handOver()
	files := func() string { return a.remote("ls-tree", "-r", "--name-only", "main") }
	b.backend = arriving{b.backend, func() {
		// Both requests need evidence for the unchanged inputs so only
		// the risk hook can prevent pay from overtaking the web check.
		for _, file := range []string{"pay", "readme"} {
			a.branchOff(file, "origin/main")
			a.write(file, "")
			if err := a.Commit(t.Context(), CommitOptions{}, []string{"-m", file}); err != nil {
				t.Error(err)
				return
			}
			a.handOver()
		}
	}, func() bool { return strings.Contains(files(), "readme") }, new(sync.Once)}
	l, turn := b.watcher()
	l.overtakeEvery = 50 * time.Millisecond
	eventually(t, "the work lands", func() bool { turn(); return strings.Contains(files(), "web/one") })
	for range 3 {
		turn()
	}
	a.wantLanded("readme web")
	if got := files(); !strings.Contains(got, "readme") || strings.Contains(got, "pay") {
		t.Errorf("landed the wrong work:\n%s\n%s", got, b.out)
	}
	if q := a.queued(); len(q.Requests) != 1 || !strings.Contains(q.Requests[0].Why, "it is about money") {
		t.Errorf("queue = %+v", q.Requests)
	}
}

// Work has to pass the checks that the hook names, and other work doesn't run them.
func TestTheRiskHookAddsChecks(t *testing.T) {
	a, b := twoMachines(t)
	a.write("trib.yaml", strings.ReplaceAll(`checks:
  good: echo good >> LOG
  security: echo security >> LOG; if test -e leak; then echo it has a secret; exit 1; fi
stages: [{name: fast, checks: [good]}]
hooks: {risk: scan}
`, "LOG", a.log))
	a.git("commit", "-q", "-am", "ask for a scan")
	a.git("push", "-q", "origin", "main")
	if err := b.run(); err != nil {
		t.Fatal(err)
	}
	a.ran()
	_, turn := b.watcher()
	files := func() string { return a.remote("ls-tree", "-r", "--name-only", "main") }
	hand := func(file string) { a.work(file, file, "1\n"); a.handOver() }

	hand("plain")
	eventually(t, "ordinary work lands", func() bool { turn(); return strings.Contains(files(), "plain") })
	if ran := a.ran(); strings.Contains(ran, "security") {
		t.Errorf("ran %s for work that needs no scan", ran)
	}
	hand("pay")
	eventually(t, "work that was scanned lands", func() bool { turn(); return strings.Contains(files(), "pay") })
	if ran := a.ran(); !strings.Contains(ran, "security") {
		t.Errorf("ran only %s", ran)
	}
	if message := a.remote("log", "-1", "--format=%B", "main"); !strings.Contains(message, "security") {
		t.Errorf("the landing has no evidence of the scan:\n%s", message)
	}
	hand("leak")
	hand("odd")
	hand("other")
	eventually(t, "the rest is decided", func() bool {
		turn()
		q := a.queued().Requests
		return strings.Contains(files(), "other") && len(q) == 2 && slices.ContainsFunc(q, func(q Request) bool { return q.State == "returned" })
	})
	for _, q := range a.queued().Requests {
		want, reason := "security failed", ReasonCheckFailed
		if q.Branch == "odd" {
			want, reason = `asks for the check "nothing"`, ReasonRiskUnknown
		}
		if !strings.Contains(q.Why, want) || q.Reason != reason {
			t.Errorf("%s is %s for %s: %s", q.Branch, q.State, q.Reason, q.Why)
		}
	}
	if got := files(); strings.Contains(got, "leak") || strings.Contains(got, "odd") {
		t.Errorf("landed\n%s", got)
	}
}

func TestWhichChecksTheRiskHookAsksFor(t *testing.T) {
	l := &lander{report: QueueReport{Risks: map[string]Risk{"a": {Checks: []string{"x"}}, "b": {Checks: []string{"x", "y"}}}}}
	if got := l.asks([]Request{{SHA: "a"}, {SHA: "b"}, {SHA: "c"}}); !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf("asks for %v", got)
	}
	if got := l.asks([]Request{{SHA: "a", reverts: "c"}}); got != nil {
		t.Errorf("asks for %v of what trib reverts", got)
	}
}

// The hook hears who reviewed what, and again once somebody has.
func TestTheRiskHookHearsOfReviews(t *testing.T) {
	a, b := withForge(t, "hooks: {risk: reviews}\n")
	_, turn := b.watcher()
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
	if last := all[2]; last.Review != "reviewed" || last.TipReview != "reviewed" || last.Queued != "person" || len(last.Agents) != 0 || !reflect.DeepEqual(last.Pulls, want) {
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

// A team can see what its hook makes of a branch before anything depends on it.
func TestTryingTheRiskHook(t *testing.T) {
	a, b := withForge(t, "hooks: {risk: {use: gate, required: true}}\n")
	ask := func(try RiskTrial) *RiskTrialResult {
		t.Helper()
		r, err := a.TryRisk(t.Context(), "main", try)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a.onTop("work", "origin/main", "one")
	refs := a.remote("for-each-ref")
	// Nobody else has heard of this branch yet.
	r := ask(RiskTrial{})
	w := r.Question.Work[0]
	if w.Branch != "work" || w.Commit != a.git("rev-parse", "work") || !slices.Equal(w.Files, []string{"one"}) || w.Queued != "person" || w.Review != "" {
		t.Errorf("asked about %+v", w)
	}
	if r.Program != "trib-hook-gate" || r.Question.Head != a.git("rev-parse", "origin/main") || !strings.Contains(r.Held, "needs somebody else") {
		t.Errorf("got %+v", r)
	}
	if r := ask(RiskTrial{Branch: "work", Queued: "agent", Approved: []string{"ann"}}); r.Held != "" || r.Risk == nil || r.Question.Work[0].Queued != "agent" {
		t.Errorf("held for %q though Ann approved it: %+v", r.Held, r)
	}
	if now := a.remote("for-each-ref"); now != refs {
		t.Errorf("the remote had\n%s\nand now\n%s", refs, now)
	}
	// What the watcher knows of reviews counts, and it hears the same.
	a.handOver()
	b.pulls(adapter.Pull{Branch: "work", Author: "kim", Reviews: approved(a.git("rev-parse", "work"))[:0]})
	l, turn := b.watcher()
	eventually(t, "it is held", func() bool { turn(); return len(l.report.Risks) == 1 && l.report.Pulls != nil })
	turn()
	r = ask(RiskTrial{Branch: "work"})
	if w := r.Question.Work[0]; w.Review != "none" || len(w.Pulls) != 1 || w.Pulls[0].By != "kim" {
		t.Errorf("asked about %+v", w)
	}
	// A program that trib.yaml doesn't name, which has nothing to say.
	program := filepath.Join(t.TempDir(), "mine")
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho '{\"work\": []}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := ask(RiskTrial{Branch: "work", Use: program}); r.Answer != nil || !strings.Contains(r.Held, "requires its answer") {
		t.Errorf("got %+v", r)
	}
	for want, try := range map[string]RiskTrial{
		"isn't installed": {Branch: "work", Use: "absent"}, "no branch": {Branch: "nowhere"},
		"nothing that main": {Branch: "main"}, "needs a /": {Branch: "work", Use: "my.py"},
	} {
		if _, err := a.TryRisk(t.Context(), "main", try); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: got %v, want %q", try, err, want)
		}
	}
}

func TestApproveOnPage(t *testing.T) {
	for _, pr := range []bool{false, true} {
		t.Run(map[bool]string{false: "branch", true: "pull"}[pr], func(t *testing.T) {
			a, b := withForge(t, "hooks: {risk: {use: policy, required: true}}\n")
			buildAdapter(t, "trib-hook-policy", "trib-hook-policy")
			a.write(".trib/risk.yaml", "rules: [{files: [sensitive], review: required}]\n")
			a.recordStaged("require review")
			a.git("push", "-q", "origin", "main")
			a.onTop("before", "origin/main", "one")
			a.handOver()
			a.onTop("work", "before", "sensitive")
			a.handOver()
			a.onTop("after", "work", "three")
			a.handOver()
			sha := a.git("rev-parse", "work")
			if pr {
				b.pulls(adapter.Pull{Branch: "work", Head: sha})
			}
			l, turn := b.watcher()
			l.page = newPageLink(nil)
			var target ReviewTarget
			eventually(t, "only the safe prefix lands", func() bool {
				turn()
				q := a.queued()
				if a.landed() != "before" || len(q.Requests) != 2 || q.Requests[0].Review == nil {
					return false
				}
				target = *q.Requests[0].Review
				return target.Commit == sha && (target.Pull != 0) == pr
			})
			approve := func(r ReviewTarget, at time.Time) {
				l.page.reviewsForWork = []PageReview{{ReviewTarget: r, By: "ann", Time: at}}
				turn()
			}
			stale := target
			stale.Request = "old"
			approve(stale, time.Now())
			stale = target
			stale.Head = "old"
			approve(stale, time.Now())
			approve(target, time.Now().Add(-2*AskFresh))
			a.wantLanded("before")
			if pr {
				b.pulls(adapter.Pull{Branch: "work", Head: sha, Draft: true})
				approve(target, time.Now())
				a.wantLanded("before")
				b.pulls(adapter.Pull{Branch: "work", Head: sha})
			}
			approve(target, time.Now())
			eventually(t, "the approved change and then its child land", func() bool { turn(); return a.landed() == "before work after" })
			if !strings.Contains(a.git("log", "origin/main", "--format=%B"), "Trib-Approved-By: ann "+sha) {
				t.Error("approval absent from history")
			}
		})
	}
}

func TestRequestChangesOnPage(t *testing.T) {
	a, b := withForge(t, "hooks: {risk: {use: policy, required: true}}\n")
	buildAdapter(t, "trib-hook-policy", "trib-hook-policy")
	a.write(".trib/risk.yaml", "rules: [{files: [sensitive], review: required}]\n")
	a.recordStaged("require review")
	a.git("push", "-q", "origin", "main")
	a.onTop("work", "origin/main", "sensitive")
	a.handOver()
	a.onTop("child", "work", "another")
	a.handOver()
	l, turn := b.watcher()
	l.page = newPageLink(nil)
	review := func() (target ReviewTarget) {
		t.Helper()
		eventually(t, "waiting for the writer", func() bool {
			turn()
			for _, q := range a.queued().Requests {
				if q.Branch == "work" && q.Review != nil {
					target = *q.Review
					return true
				}
			}
			return false
		})
		return
	}
	target := review()
	reject := PageReview{ReviewTarget: target, By: "ann", Time: time.Now(), Feedback: "Use a longer timeout"}
	stale := reject
	stale.Head = "previous"
	expired := reject
	expired.Time = time.Now().Add(-2 * AskFresh)
	l.page.reviewsForWork = []PageReview{stale, expired}
	turn()
	if got := review(); got != target {
		t.Fatalf("target changed: %+v", got)
	}
	l.page.reviewsForWork = []PageReview{reject}
	if ok, err := l.recheck(t.Context(), target.Head, []Request{l.about[target.Request]}); err != nil || ok {
		t.Fatalf("rejection before final push: %v, %v", ok, err)
	}
	returned := func() {
		t.Helper()
		eventually(t, "feedback returned and child blocked", func() bool {
			turn()
			q := a.queued()
			if len(q.Requests) != 2 || len(q.Landed) > 0 {
				t.Fatalf("queue after decision: %+v", q)
			}
			work, child := q.Requests[0], q.Requests[1]
			return work.State == QueueStateReturned && work.Reason == ReasonChangesRequested &&
				strings.Contains(work.Why, "ann requested changes") && strings.Contains(work.Why, reject.Feedback) &&
				strings.Contains(work.Next, "commit the changes") && work.Review == nil && child.State == QueueStateHeld &&
				child.Reason == ReasonBranchCameBack
		})
	}
	returned()
	// A fresh watcher has no page history. A new handover of that SHA is still rejected.
	l, turn = b.watcher()
	l.page = newPageLink(nil)
	a.handOverBranch("work")
	returned()
	a.write("sensitive", "fixed\n")
	a.recordStaged("respond to ann")
	a.handOver()
	next := review()
	if next.Commit == target.Commit {
		t.Fatal("old commit offered again")
	}
	l.page.reviewsForWork = []PageReview{reject, {ReviewTarget: target, By: "ann", Time: time.Now()}}
	turn()
	a.wantLanded("")
	l.page.reviewsForWork = []PageReview{{ReviewTarget: next, By: "ann", Time: time.Now()}}
	eventually(t, "the newly reviewed fix lands", func() bool { turn(); return strings.HasPrefix(a.landed(), "work") })
}
