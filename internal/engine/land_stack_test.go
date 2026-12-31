package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/protocol"
)

// plans sets what the adapter for stacks says before and after it made one ready.
func (f *fixture) plans(plan, ready adapter.StackPlan) {
	f.t.Helper()
	for name, p := range map[string]adapter.StackPlan{"plan": plan, "ready": ready} {
		f.answers(name, asJSON(f.t, p))
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// calls is what the adapter for stacks was asked, in order.
func (f *fixture) calls() string {
	data, _ := os.ReadFile(filepath.Join(f.repo.Dir, ".git", "calls"))
	return strings.Join(strings.Fields(string(data)), " ")
}

func (f *fixture) landStack(action StackAction) error {
	f.out.Reset()
	return f.LandStack(context.Background(), "main", "", action, WaitOptions{NoWait: true, Interval: time.Millisecond})
}

// A tool can make one pull request of the whole stack, as Stackit does.
func TestLandingACombinedStack(t *testing.T) {
	t.Parallel()
	for _, action := range []StackAction{StackAbort, StackSubmit} {
		abort := action == StackAbort
		t.Run(map[bool]string{true: "abort", false: "finalize"}[abort], func(t *testing.T) {
			a, b, p, pulls := preparedStack(t)
			ctx := context.Background()
			c, base := p.Combined, a.remoteMain()
			a.plans(adapter.StackPlan{Combines: true, Members: p.Members}, p)
			if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "needs an active trib watch -land") {
				t.Fatalf("missing worker: %v", err)
			}
			if err := a.landStack(StackPreview); err != nil || !strings.Contains(a.out.String(), "not ready: stack landing needs an active trib watch -land") {
				t.Fatalf("%v\n%s", err, a.out)
			}
			data := asJSON(t, Worker{Updated: time.Now()})
			if err := b.repo.publish(ctx, protocol.Workers+"main", data, true); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := a.landStack(StackSubmit); err != nil {
					t.Fatal(err)
				}
			}
			// Another clone remembers nothing, so there the adapter says what the stack was. Only
			// the exact request authorizes waiting for it.
			fourth := *c
			fourth.Number = 4
			b.answers("made", asJSON(t, adapter.StackPlan{Combines: true, Combined: &fourth, Members: p.Members}))
			if err := b.ResumeStack(ctx, "main", 4, WaitOptions{Timeout: time.Second, Interval: time.Millisecond}); err == nil || !strings.Contains(err.Error(), "isn't for #4") {
				t.Fatalf("wrong PR: %v", err)
			}
			b.answers("made", asJSON(t, p))
			if err := b.ResumeStack(ctx, "main", 3, WaitOptions{Timeout: 200 * time.Millisecond, Interval: time.Millisecond}); !errors.Is(err, ErrWaiting) {
				t.Fatalf("resume: %v", err)
			}
			if !abort {
				pulls[2].Reviews = approved(c.Commit)
				b.stackReviews(pulls)
				b.mustTick()
				a.wantLanded(c.Branch)
				if err := a.landStack(StackAbort); err == nil || !strings.Contains(err.Error(), "already landed") {
					t.Fatalf("late abort: %v", err)
				}
			}
			if err := a.landStack(action); err == nil || !strings.Contains(err.Error(), "repeat the command") {
				t.Fatalf("cleanup failure: %v", err)
			}
			a.answers("finish", `{"done": true}`)
			b.answers("finish", `{"done": true}`)
			want := "plan plan plan ready landed landed"
			if abort {
				want = "plan plan plan ready back back"
			}
			if err := a.landStack(action); err != nil {
				t.Fatal(err)
			}
			if got := a.calls(); got != want {
				t.Errorf("asked %q, want %q", got, want)
			}
			if !abort {
				if err := b.ResumeStack(ctx, "main", 3, WaitOptions{Interval: time.Millisecond}); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err := b.ResumeStack(ctx, "main", 3, WaitOptions{Timeout: time.Second, Interval: time.Millisecond}); err == nil || !strings.Contains(err.Error(), "neither queued nor landed") {
				t.Fatalf("withdrawn: %v", err)
			}
			b.stackReviews(pulls)
			b.mustTick()
			if a.remoteMain() != base || a.git("ls-remote", "origin", protocol.RequestPrefix("main")+c.Branch) != "" {
				t.Fatal("withdrawal left a request or landed")
			}
		})
	}
}

func TestPreparedStackKeepsItsLandingPull(t *testing.T) {
	a, b, plan, _ := preparedStack(t)
	if err := b.repo.publish(t.Context(), protocol.Workers+"main", asJSON(t, Worker{Updated: time.Now()}), true); err != nil {
		t.Fatal(err)
	}
	c := plan.Combined
	b.git("fetch", "-q", "origin")
	b.git("switch", "-q", "-c", c.Branch, "origin/"+c.Branch)
	b.start("Work on the adapter's branch")
	notice := protocol.Announcements + c.Branch
	original := a.atRemote(notice)
	plan.Keep, plan.Notes = "private", []string{"for the submitter"}
	a.plans(adapter.StackPlan{Combines: true, Members: plan.Members}, plan)
	if err := a.landStack(StackSubmit); err != nil {
		t.Fatal(err)
	}
	check := func(first bool) {
		t.Helper()
		q := a.request(c.Branch)
		if (q.First != nil) != first {
			t.Fatalf("priority = %+v, want first = %v", q.First, first)
		}
		if original == "" || a.atRemote(notice) != original {
			t.Fatal("the stack request consumed the adapter branch's announcement")
		}
		if q.SHA != c.Commit || q.Title != "Land #3 (2 pull requests)" || q.landing == nil || q.landing.Pull != *c {
			t.Fatalf("wrong landing request: %+v", q)
		}
		body := a.git("show", "-s", "--format=%B", string(q.marker))
		if strings.Contains(body, plan.Keep) || strings.Contains(body, plan.Notes[0]) {
			t.Fatalf("adapter data in the published request: %s", body)
		}
		if len(q.landing.Members) != len(plan.Members) {
			t.Fatalf("stack on request: %+v", q.landing)
		}
	}
	check(false)
	a.prioritize(c.Branch, Priority{By: "Ann"})
	check(true)
	a.prioritize(c.Branch, Priority{Undo: true})
	check(false)
}

func TestPreparedStackRejectsChangedLandingPull(t *testing.T) {
	a, b, plan, _ := preparedStack(t)
	if err := b.repo.publish(t.Context(), protocol.Workers+"main", asJSON(t, Worker{Updated: time.Now()}), true); err != nil {
		t.Fatal(err)
	}
	a.plans(adapter.StackPlan{Combines: true, Members: plan.Members}, plan)
	c := plan.Combined
	branch := "refs/heads/" + c.Branch
	a.git("push", "-q", "-f", "origin", "top:"+branch)
	if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "changed or disappeared") {
		t.Fatalf("changed pull: %v", err)
	}
	if a.atRemote(branch) != plan.Members[1].Commit || len(a.queued().Requests) != 0 {
		t.Fatal("changed or queued the branch of a stale pull request")
	}
}

func TestCombinedStackWhereOnlyBranchesCanBePushed(t *testing.T) {
	a, b, plan, pulls := preparedStack(t)
	c := plan.Combined
	a.plans(adapter.StackPlan{Combines: true, Members: plan.Members}, plan)
	for _, worker := range []Worker{
		{Updated: time.Now().Add(-quietAfter)},
		{Updated: time.Now(), OnlyChecks: true},
	} {
		if err := b.repo.publish(t.Context(), protocol.Workers+"main", asJSON(t, worker), true); err != nil {
			t.Fatal(err)
		}
		if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "needs an active trib watch -land") {
			t.Fatalf("worker %+v: %v", worker, err)
		}
	}
	data := asJSON(t, Worker{Updated: time.Now()})
	if err := b.repo.publish(t.Context(), protocol.Workers+"main", data, true); err != nil {
		t.Fatal(err)
	}
	a.refuse("refs/trib/requests/*")
	name := "refs/heads/" + protocol.RequestBranchPrefix("main") + c.Branch
	if err := a.landStack(StackSubmit); err != nil {
		t.Fatal(err)
	}
	id := a.atRemote(name)
	if id == "" || a.atRemote("refs/heads/"+c.Branch) != c.Commit {
		t.Fatal("missing marker or changed combined branch")
	}
	if err := a.landStack(StackSubmit); err != nil || a.atRemote(name) != id {
		t.Fatalf("repeat submission replaced the marker: %v", err)
	}
	pulls[2].Reviews = approved(c.Commit)
	b.stackReviews(pulls)
	b.mustTick()
	a.wantLanded(c.Branch)
	if a.atRemote(name) != "" {
		t.Fatal("the request survived landing")
	}
}

// chained makes a stack of two pull requests, as the forge has it.
func chained(t *testing.T, top string) (a, b *fixture, pulls []adapter.Pull) {
	a, b = withForge(t, "")
	a.onTop("bottom", "origin/main", "one")
	a.onTop("top", "bottom", top)
	plan := adapter.StackPlan{Keep: "stack"}
	for i, m := range []struct{ branch, into string }{{"bottom", "main"}, {"top", "bottom"}} {
		sha := a.git("rev-parse", m.branch)
		url := "https://forge.example/" + m.branch
		plan.Members = append(plan.Members, adapter.StackMember{Branch: m.branch, Commit: sha, Into: m.into, Number: i + 1, URL: url})
		pulls = append(pulls, adapter.Pull{Branch: m.branch, Head: sha, Into: m.into, Number: i + 1, URL: url, Stacked: true})
	}
	a.plans(plan, plan)
	a.answers("finish", `{"done": true}`)
	b.stackReviews(pulls)
	b.mustTick()
	return a, b, pulls
}

func flat(pulls []adapter.Pull) []adapter.Pull {
	for i := range pulls {
		pulls[i].Into, pulls[i].Stacked = "main", false
	}
	return pulls
}

// Without a combined pull request, the top of the stack lands once all of it is approved.
func TestLandingAStackOfTheForge(t *testing.T) {
	a, b, pulls := chained(t, "two")
	pulls[0].Reviews = approved(pulls[0].Head)
	b.stackReviews(pulls)
	b.mustTick()
	if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "#2 needs a person's approval") || strings.Contains(err.Error(), "#1") {
		t.Fatalf("not approved: %v", err)
	}
	if err := a.landStack(StackPreview); err != nil || !strings.Contains(a.out.String(), "#2 top at") || !strings.Contains(a.out.String(), "not ready") {
		t.Fatalf("%v\n%s", err, a.out)
	}
	if got := a.calls(); got != "plan plan" {
		t.Fatalf("changed something without an approval: %q", got)
	}
	pulls[1].Reviews = approved(pulls[1].Head)
	b.stackReviews(pulls)
	b.mustTick()
	if err := a.landStack(StackSubmit); err != nil {
		t.Fatal(err)
	}
	// Asking again doesn't put it at the end of the line, and it is still shown as a stack.
	before := a.request("top")
	if before.SHA != pulls[1].Head || before.Title != "Land top (2 pull requests)" || before.landing == nil || before.landing.separate() {
		t.Fatalf("wrong landing request: %+v", before)
	}
	if err := a.landStack(StackSubmit); err != nil {
		t.Fatal(err)
	}
	after := a.queued().Requests
	if len(after) != 1 || after[0].marker != before.marker {
		t.Errorf("handed over again: %+v", after)
	}
	if s := after[0].Stack; s == nil || s.Approval != "individual" || len(s.Members) != 2 || s.Members[1].Base != "bottom" || !s.Members[0].Approved {
		t.Errorf("stack = %+v", s)
	}
	b.stackReviews(flat(pulls))
	b.mustTick()
	a.wantLanded("top")
	for _, m := range pulls {
		a.git("fetch", "-q", "origin")
		a.git("merge-base", "--is-ancestor", m.Head, "origin/main")
	}
	if err := a.landStack(StackSubmit); err != nil {
		t.Fatal(err)
	}
	if got := a.calls(); got != "plan plan plan ready landed" {
		t.Errorf("asked %q", got)
	}
}

func TestPreparedStackMustMatchPreview(t *testing.T) {
	a, b, pulls := chained(t, "two")
	for i := range pulls {
		pulls[i].Reviews = approved(pulls[i].Head)
	}
	b.stackReviews(pulls)
	b.mustTick()
	var plan adapter.StackPlan
	for _, m := range pulls {
		plan.Members = append(plan.Members, adapter.StackMember{Branch: m.Branch, Commit: m.Head, Into: m.Into, Number: m.Number, URL: m.URL})
	}
	ready := plan
	ready.Combines = true
	a.plans(plan, ready)
	if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "differs from the preview") {
		t.Fatalf("changed preparation: %v", err)
	}
	if len(a.queued().Requests) != 0 {
		t.Fatal("queued a stack that changed after preview")
	}
}

func TestDriftedPreparationRetainsActualCandidate(t *testing.T) {
	for _, reused := range []bool{false, true} {
		t.Run(map[bool]string{true: "reused", false: "new"}[reused], func(t *testing.T) {
			a, b, plan, _ := preparedStack(t)
			if err := b.repo.publish(t.Context(), protocol.Workers+"main", asJSON(t, Worker{Updated: time.Now()}), true); err != nil {
				t.Fatal(err)
			}
			preview := adapter.StackPlan{Combines: true, Members: slices.Clone(plan.Members)}
			plan.Combined.Number = 9
			plan.Members[0].Number = 5
			plan.Reused = reused
			a.plans(preview, plan)
			if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "differs from the preview") {
				t.Fatalf("drifted preparation: %v", err)
			}
			if len(a.queued().Requests) != 0 {
				t.Fatal("queued a drifted preparation")
			}
			if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "before trying again") {
				t.Fatalf("retried while cleanup was pending: %v", err)
			}
			if !reused {
				if err := a.landStack(StackAbort); err == nil || !strings.Contains(err.Error(), "#9") {
					t.Fatalf("cleanup failure should report the actual PR: %v", err)
				}
				a.answers("finish", `{"done":true}`)
			}
			if err := a.landStack(StackAbort); err != nil || !strings.Contains(a.out.String(), "#9") {
				t.Fatalf("cleanup: %v\n%s", err, a.out)
			}
			want := "plan ready"
			if !reused {
				want += " back back"
			}
			if a.calls() != want {
				t.Fatalf("asked %q, want %q", a.calls(), want)
			}
			if left := a.git("for-each-ref", "refs/trib/local-stack/"); left != "" {
				t.Errorf("still remembers %s", left)
			}
		})
	}
}

func TestAbortPreservesAReusedPullAndOnlyWithdrawsItsOwnRequest(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{true: "existing request", false: "own request"}[existing], func(t *testing.T) {
			a, b, plan, _ := preparedStack(t)
			if err := b.repo.publish(t.Context(), protocol.Workers+"main", asJSON(t, Worker{Updated: time.Now()}), true); err != nil {
				t.Fatal(err)
			}
			c := plan.Combined
			if existing {
				ref, _, err := b.sync(t.Context(), "main")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := b.handOverStack(t.Context(), ref, "main", "existing request", landingOf(plan)); err != nil {
					t.Fatal(err)
				}
			}
			plan.Reused = true
			a.plans(adapter.StackPlan{Combines: true, Members: plan.Members}, plan)
			if err := a.landStack(StackSubmit); err != nil {
				t.Fatal(err)
			}
			before := a.request(c.Branch)
			err := a.landStack(StackAbort)
			request := protocol.RequestPrefix("main") + c.Branch
			if existing {
				if err == nil || !strings.Contains(err.Error(), "still queued and may land") {
					t.Fatalf("abort did not report the still queued request: %v", err)
				}
				if before.marker == "" || a.atRemote(request) != string(before.marker) {
					t.Fatal("abort withdrew someone else's request")
				}
			} else if err != nil || a.atRemote(request) != "" {
				t.Fatalf("abort did not withdraw this clone's request: %v", err)
			}
			if a.calls() != "plan ready" {
				t.Fatalf("called the adapter to withdraw a reused pull request: %q", a.calls())
			}
		})
	}
}

func TestAStackThatIsHandedBackIsAStackAgain(t *testing.T) {
	a, b, pulls := chained(t, "broken")
	for i := range pulls {
		pulls[i].Reviews = approved(pulls[i].Head)
	}
	b.stackReviews(pulls)
	b.mustTick()
	if err := a.landStack(StackSubmit); err != nil {
		t.Fatal(err)
	}
	b.stackReviews(flat(pulls))
	b.mustTick()
	a.wantState("returned", "")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var s localStack
	local := strings.TrimSpace(a.git("for-each-ref", "--format=%(refname)", "refs/trib/local-stack/"))
	if err := a.repo.readReport(local, &s); err != nil {
		t.Fatal(err)
	}
	if err := a.awaitStack(ctx, "main", local, s, WaitOptions{Interval: time.Millisecond}); !errors.Is(err, ErrReturned) {
		t.Fatal(err)
	}
	if got := a.calls(); got != "plan ready back" {
		t.Errorf("asked %q", got)
	}
	if left := a.git("for-each-ref", "refs/trib/local-stack/"); left != "" {
		t.Errorf("still remembers %s", left)
	}
}

func TestStacksThatCannotLand(t *testing.T) {
	a, _, _ := chained(t, "two")
	plan := func() (p adapter.StackPlan) {
		data, _ := os.ReadFile(filepath.Join(a.repo.Dir, ".git", "plan"))
		json.Unmarshal(data, &p)
		return p
	}
	good := plan()
	other := good
	other.Members = append([]adapter.StackMember{}, good.Members...)
	other.Members[0].Commit = a.git("rev-parse", "origin/main")
	a.plans(other, other)
	if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "bottom changed") {
		t.Errorf("not what the remote has: %v", err)
	}
	a.git("switch", "-q", "bottom")
	a.git("commit", "-q", "--amend", "-m", "other")
	a.git("push", "-q", "-f", "origin", "bottom")
	other.Members[0].Commit = a.git("rev-parse", "bottom")
	a.git("switch", "-q", "top")
	a.plans(other, other)
	if err := a.landStack(StackSubmit); err == nil || !strings.Contains(err.Error(), "Restack it") {
		t.Errorf("top lacks what is below: %v", err)
	}
	if got := a.calls(); strings.Contains(got, "ready") {
		t.Errorf("asked %q", got)
	}
}

func TestAPullRequestInAStackKeepsItsBase(t *testing.T) {
	a, b, pulls := chained(t, "two")
	pulls[0].Reviews, pulls[1].Reviews = approved(pulls[0].Head), approved(pulls[1].Head)
	b.stackReviews(pulls)
	a.handOverBranch("top")
	b.mustTick()
	a.wantState("held", "trib land --stack")
}
