// Package adapter is the contract between trib and the programs that connect it to
// other tools. An adapter gets one JSON request on its standard input and writes one
// JSON answer to its standard output. If it can't answer, it says why on its standard
// error and exits with a status other than 0. Adapters can be in any language: this
// package only saves the ones in Go some work.
//
// ADAPTERS.md has the rest.
package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

// Version changes when an older adapter would misunderstand a request. New fields
// alone don't change it, so ignore those you don't know.
const Version = 1

// PrivatePrefix begins the names of environment variables that trib passes on to
// adapters and hooks, and hides from checks.
const PrivatePrefix = "TRIB_ADAPTER_"

// LoginPrefix begins the names of those that only an adapter of the kind connect gets, since they
// open every repository that it reaches.
const LoginPrefix = PrivatePrefix + "LOGIN_"

// StacksRequest asks what each branch builds on. The adapter runs in a clone of the
// repository, so it can use git there.
type StacksRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"`    // "stacks"
	Remote  string `json:"remote"` // git's name for where the branches are, such as origin
	Target  string `json:"target"` // the branch that work lands on, such as main
	// Branches are the ones on the remote that haven't landed.
	Branches []string `json:"branches"`
}

// StacksAnswer has the branches that the tool knows about, in any order. trib works
// out the others from the commits.
type StacksAnswer struct {
	Branches []StackedBranch `json:"branches"`
}

// StackedBranch says that a branch builds on another, or directly on the target.
type StackedBranch struct {
	Pull  int    `json:"pull,omitempty"`
	Scope string `json:"scope,omitempty"`
	Name  string `json:"name"`
	On    string `json:"on"`
	// Locked says why the branch must not land yet, if somebody locked it in the tool.
	Locked string `json:"locked,omitempty"`
}

// PullsRequest asks which pull requests are open, and what people said about them.
type PullsRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"`    // "pulls"
	Remote  string `json:"remote"` // git's name for where the branches are, such as origin
	Target  string `json:"target"` // the branch that work lands on, such as main
	// Branches are the ones on the remote that haven't landed, and now and then those that
	// have and that trib is about to delete.
	Branches []string `json:"branches"`
	// ObservedAt and Observed describe the heads that trib saw before asking the forge.
	// An adapter can match a command without its own commit to a head if the command
	// came between that head's Since and ObservedAt.
	ObservedAt time.Time               `json:"observed_at,omitzero"`
	Observed   map[string]ObservedHead `json:"observed,omitempty"`
}

// ObservedHead is the exact commit seen on a branch and when trib first saw it there.
type ObservedHead struct {
	Commit string    `json:"commit"`
	Since  time.Time `json:"since"`
}

// PullsAnswer has at most one open pull request for each branch. If there are several,
// the one into the target counts, or else the newest.
type PullsAnswer struct {
	Pulls []Pull `json:"pulls"`
	// Closed has the newest pull request of branches without an open one, as far as that is
	// easy to find out. Unless it was merged, trib doesn't land its commits.
	Closed []Pull `json:"closed,omitempty"`
	// CommitURL is where people can look at a commit, with CommitMark in place of its full hash.
	CommitURL string `json:"commit_url,omitempty"`
	// NewPullURL opens the forge's form with {branch} in the path and {title} in the query.
	NewPullURL string `json:"new_pull_url,omitempty"`
}

// CommitMark is where the hash of a commit goes in an address.
const CommitMark = "{commit}"

// Pull is a pull request, or whatever the forge calls that.
type Pull struct {
	Head   string `json:"head,omitempty"` // exact commit at the forge, required for closed ones and for Stackit consolidations
	Branch string `json:"branch"`
	Into   string `json:"into"` // the branch it asks to be merged into
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Author string `json:"author,omitempty"` // who opened it, by the same names as in Reviews
	Draft  bool   `json:"draft,omitempty"`
	// Submit requests automatic submission of this exact head. Review still applies.
	Submit bool `json:"submit,omitempty"`
	// Cancelled is when a person last asked there to take it out of the queue. trib withdraws what
	// was handed over before then, whoever did that.
	Cancelled time.Time `json:"cancelled,omitzero"`
	// Again is when a person last asked there to land it. If trib handed it back before then, it
	// tries the same commit once more.
	Again time.Time `json:"again,omitzero"`
	// Stacked says that the forge has it in a stack, and so doesn't let its base change.
	Stacked bool `json:"stacked,omitempty"`
	// Ended is when a closed one was closed, and Merged says that it was merged then.
	Ended  time.Time `json:"ended,omitzero"`
	Merged bool      `json:"merged,omitempty"`
	// Reviews are the last word of each person who may change the repository. Leave out
	// those who only commented, and programs.
	Reviews []Review `json:"reviews,omitempty"`
}

// Review is what someone decided about a pull request. Whether that still counts once
// there are newer commits is up to trib.
type Review struct {
	By     string `json:"by"`
	Says   string `json:"says"`             // Approved or Changes
	Commit string `json:"commit,omitempty"` // what they looked at, in full
	// Time is when they said it, if the forge doesn't know what they looked at. trib then
	// takes what was on the branch, if that hasn't changed since.
	Time time.Time `json:"time,omitzero"`
}

const (
	Approved = "approved"
	Changes  = "changes" // they asked for some
)

// MergeRequest asks for files that git can't merge because both sides changed the same
// lines. The adapter should only settle what is certain, since no person looks at it.
type MergeRequest struct {
	Version int            `json:"version"`
	Ask     string         `json:"ask"` // "merge"
	Files   []ConflictFile `json:"files"`
}

// ConflictFile has all three versions of a file, which are always text.
type ConflictFile struct {
	Path   string `json:"path"`
	Base   string `json:"base"`   // what both sides started from
	Ours   string `json:"ours"`   // on the target
	Theirs string `json:"theirs"` // of the work that is to land
}

// MergeAnswer has the files that could be merged. Leave out the others.
type MergeAnswer struct {
	Files []MergedFile `json:"files"`
}

// MergedFile is the whole file, without any conflict left in it.
type MergedFile struct {
	Path   string  `json:"path"`
	Merged *string `json:"merged"`
}

// Merge is the main function of an adapter that answers MergeRequests.
func Merge(answer func(context.Context, MergeRequest) (MergeAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "merge", answer) })
}

// NewsRequest is what someone sent to the page's /hooks/forge. Anyone can do that, so the
// first thing to find out is whether it does come from the forge.
type NewsRequest struct {
	Version int               `json:"version"`
	Ask     string            `json:"ask"`     // "news"
	Headers map[string]string `json:"headers"` // their names are in lower case
	Body    []byte            `json:"body"`    // in base64, because a signature is about each byte
}

// NewsAnswer says what it is about. trib only takes it as a reason to look, so it does no
// harm if something comes twice or late.
type NewsAnswer struct {
	Refused bool   `json:"refused,omitempty"` // it isn't from the forge
	News    []News `json:"news"`
}

// News is something that changed on the forge.
type News struct {
	Kind   string `json:"kind"`             // Pushed or PullChanged
	Branch string `json:"branch,omitempty"` // if that is known
}

const (
	Pushed      = "pushed"
	PullChanged = "pull-changed" // or what people said about it did
)

// DeployRequest asks for a commit to run in a stage's environment. trib asks the same
// again every few seconds until the answer is Deployed or Failed, maybe from another
// process, since trib can be what is being deployed. So the adapter only starts what isn't
// under way yet, and answers right away.
type DeployRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"`    // "deploy"
	Stage   string `json:"stage"`  // its name in trib.yaml
	Commit  string `json:"commit"` // in full
	// Since is when somebody asked for this. A deployment of the same commit that failed
	// before then doesn't count, because they want another try.
	Since time.Time `json:"since"`
	// With has what the stage asks for with asks in trib.yaml, by name, such as a version.
	With map[string]string `json:"with,omitempty"`
}

// DeployJob is work the deployment started outside the connected pool.
// State is queued, running, passed, failed or skipped.
type DeployJob struct {
	Worker  string    `json:"worker"` // on-demand provider
	Name    string    `json:"name"`
	State   string    `json:"state"`
	Step    string    `json:"step,omitempty"` // current step, or the one that failed
	URL     string    `json:"url,omitempty"`
	Started time.Time `json:"started,omitzero"`
	Ended   time.Time `json:"ended,omitzero"`
}

// DeployAnswer is how far that has got.
type DeployAnswer struct {
	Jobs  []DeployJob `json:"jobs,omitempty"`
	State string      `json:"state"`         // Deploying, Deployed or Failed
	Why   string      `json:"why,omitempty"` // what it waits for, or why it failed
	URL   string      `json:"url,omitempty"` // where a person can follow it
}

const (
	Deploying = "deploying"
	Deployed  = "deployed" // everything runs that commit
	Failed    = "failed"
)

// WorkersRequest asks for a number of workers, which are machines or processes that run
// `trib work`. trib asks when the number changes, and the same again every minute, so that
// one that died is replaced. The adapter only starts and stops what it has to, and answers
// right away: trib sees a worker once that connects.
type WorkersRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"` // "workers"
	Want    int    `json:"want"`
}

// WorkersAnswer says how many there are now, those that are still starting included.
type WorkersAnswer struct {
	Have int    `json:"have"`
	Why  string `json:"why,omitempty"` // why that isn't what trib wants
	// CanDrain lets trib ask for fewer workers while checks run. Stopping
	// workers must give their checks time to finish, even on a full rollout.
	CanDrain bool `json:"can_drain,omitempty"`
}

// Workers is the main function of an adapter that answers WorkersRequests.
func Workers(answer func(context.Context, WorkersRequest) (WorkersAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "workers", answer) })
}

// ExecRequest asks an on-demand worker to run a check or step, and to wait for the answer. That can take as
// long as Within, in place of the usual 30 seconds. What the adapter prints to standard error is the
// check's output. On SIGTERM it has to stop what it started, because nobody wants the answer.
type ExecRequest struct {
	Version int      `json:"version"`
	Ask     string   `json:"ask"`    // "exec"
	Remote  string   `json:"remote"` // the git remote that has the commit
	Target  string   `json:"target"` // the branch that trib watches
	Check   string   `json:"check"`  // job name in trib.yaml
	Kind    string   `json:"kind"`   // check or step
	Stage   string   `json:"stage"`
	Secrets []string `json:"secrets,omitempty"` // names only, resolved by the workflow
	// Commit has only the files that the check may see. It is on no branch, and Ref leads to it
	// until there is an answer.
	Commit  string `json:"commit"`
	Ref     string `json:"ref"`
	Command string `json:"command"` // for sh -c, at the top of a checkout of Commit
	// Began is for the command, as TRIB_BEGAN. It is the same for all tries of one check.
	Began string `json:"began,omitempty"`
	// Fresh asks for a run without anything that earlier ones left, such as caches.
	Fresh bool `json:"fresh,omitempty"`
	// Limit is after how many seconds the command has to be stopped, if it isn't zero. The time
	// until it starts doesn't count.
	Limit  float64 `json:"limit,omitempty"`
	Within float64 `json:"within"` // how many seconds the adapter has for everything
}

// ExecAnswer says how the command went. If something else went wrong there, that is an error
// and leaves the outcome unknown.
type ExecAnswer struct {
	Passed bool `json:"passed"`
	Late   bool `json:"late,omitempty"`   // it was stopped at its limit
	Untold bool `json:"untold,omitempty"` // it exited with status 75, so it says itself that it can't tell
	// On is the platform of the machine, such as linux/amd64. Without it, a pass counts anywhere.
	On string `json:"on,omitempty"`
	// These are seconds: until a machine was there, until the command started, and that itself.
	Queue   float64 `json:"queue,omitempty"`
	Setup   float64 `json:"setup,omitempty"`
	Seconds float64 `json:"seconds"`
}

// Exec is the main function of an adapter that answers ExecRequests.
func Exec(answer func(context.Context, ExecRequest) (ExecAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "exec", answer) })
}

// RunningRequest asks what each service in a stage's environment runs. trib asks now and
// then, to notice if that isn't what somebody promoted.
type RunningRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"`   // "running"
	Stage   string `json:"stage"` // its name in trib.yaml
}

// RunningAnswer has the services that a deployment goes to, except those that never had one.
type RunningAnswer struct {
	Services []Service `json:"services"`
}

// Service is one of them.
type Service struct {
	Name   string `json:"name"`
	Commit string `json:"commit"` // in full
	// Held is the newest deployment that waits for a person there, if that is newer.
	Held *Held `json:"held,omitempty"`
}

// Held is a deployment that something else than trib started, and that the place it goes to
// only carries out once a person approves it.
type Held struct {
	Commit string `json:"commit"` // in full
	URL    string `json:"url,omitempty"`
}

// DeployWithRunning is Deploy for an adapter that can also answer RunningRequests.
func DeployWithRunning(deploy func(context.Context, DeployRequest) (DeployAnswer, error), running func(context.Context, RunningRequest) (RunningAnswer, error)) {
	run(func(ctx context.Context) error { return oneOf(ctx, on("deploy", deploy), on("running", running)) })
}

// Deploy is the main function of an adapter that answers DeployRequests.
func Deploy(answer func(context.Context, DeployRequest) (DeployAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "deploy", answer) })
}

// Stacks is the main function of an adapter that answers StacksRequests.
func Stacks(answer func(context.Context, StacksRequest) (StacksAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "stacks", answer) })
}

// Forge is the main function of an adapter that answers PullsRequests.
func Forge(answer func(context.Context, PullsRequest) (PullsAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "pulls", answer) })
}

// ForgeWithNews is Forge for an adapter that can also read what the forge sends.
func ForgeWithNews(pulls func(context.Context, PullsRequest) (PullsAnswer, error), news func(context.Context, NewsRequest) (NewsAnswer, error)) {
	run(func(ctx context.Context) error { return oneOf(ctx, on("pulls", pulls), on("news", news)) })
}

// handler answers one kind of request.
type handler struct {
	ask   string
	serve func(context.Context, io.Reader) error
}

func on[Q, A any](ask string, answer func(context.Context, Q) (A, error)) handler {
	return handler{ask, func(ctx context.Context, in io.Reader) error { return serve(ctx, in, os.Stdout, ask, answer) }}
}

// oneOf has the right one of several handlers answer.
func oneOf(ctx context.Context, handlers ...handler) error {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("reading the request: %w", err)
	}
	var what struct{ Ask string }
	json.Unmarshal(data, &what) // serve says it if that doesn't work
	for _, h := range handlers {
		if h.ask == what.Ask {
			return h.serve(ctx, bytes.NewReader(data))
		}
	}
	return handlers[0].serve(ctx, bytes.NewReader(data))
}

func run(serve func(context.Context) error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := serve(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", filepath.Base(os.Args[0]), err)
		os.Exit(1)
	}
}

func serve[Q, A any](ctx context.Context, in io.Reader, out io.Writer, ask string, answer func(context.Context, Q) (A, error)) error {
	data, err := io.ReadAll(in)
	if err != nil {
		return fmt.Errorf("reading the request: %w", err)
	}
	var what struct {
		Version int
		Ask     string
	}
	if err := json.Unmarshal(data, &what); err != nil {
		return fmt.Errorf("reading the request: %w", err)
	}
	if what.Version != Version || what.Ask != ask {
		return fmt.Errorf("can't answer %q, version %d", what.Ask, what.Version)
	}
	var q Q
	if err := json.Unmarshal(data, &q); err != nil {
		return fmt.Errorf("reading the request: %w", err)
	}
	a, err := answer(ctx, q)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(a)
}

// RiskRequest is what the hook for risk gets. It runs in a clone that has the commits.
type RiskRequest struct {
	Version int        `json:"version"`
	Event   string     `json:"event"` // risk
	Repo    string     `json:"repo"`
	Branch  string     `json:"branch"` // where the work is to land
	Head    string     `json:"head"`   // its newest commit
	Work    []RiskWork `json:"work"`
}

// RiskWork is something that waits to land.
type RiskWork struct {
	Commit string `json:"commit"`
	Branch string `json:"branch"`
	Title  string `json:"title"`
	Author string `json:"author"`
	// Person is whom the work belongs to, and Agents are the tools that worked on it. Queued is
	// "agent" or "person", for who handed it over, and is left out if trib did that by itself.
	// All of this is what the work says about itself.
	Person string   `json:"person,omitempty"`
	Agents []string `json:"agents,omitempty"`
	Queued string   `json:"queued,omitempty"`
	Files  []string `json:"files"` // what it changes
	// Review is "reviewed" if somebody else approved it, "own" if only whoever opened its pull
	// request did, and "none" if nobody has. It is left out if trib doesn't know, which is so
	// for projects without an adapter for their forge. If it changes, trib asks again.
	Review string `json:"review,omitempty"`
	// TipReview covers this commit. A prepared combined stack can be approved
	// as a whole or on every member at its exact commit.
	TipReview string     `json:"tip_review,omitempty"`
	Pulls     []RiskPull `json:"pulls,omitempty"` // its open pull requests, several for a stack
}

// RiskPull is a pull request, and who approved the commits that wait to land.
type RiskPull struct {
	Number   int      `json:"number"`
	URL      string   `json:"url,omitempty"`
	By       string   `json:"by,omitempty"` // who opened it
	Approved []string `json:"approved,omitempty"`
}

// RiskAnswer says how risky each piece of work is, by a team's own measure. Work that
// isn't in it is treated as if nobody had asked.
type RiskAnswer struct {
	Work []Risk `json:"work"`
}

// Risk is what a team makes of a piece of work. Level can be any short text: trib only
// shows it. The others make a difference. With Alone, the work is tested by itself.
type Risk struct {
	// ForHead limits the answer to this target commit when policy lives in Git.
	ForHead string `json:"for_head,omitempty"`
	Commit  string `json:"commit"`
	Level   string `json:"level"`
	Reason  string `json:"reason,omitempty"`
	Alone   bool   `json:"alone,omitempty"`
	// Approval holds the work and says why, such as "needs somebody from the data team". trib
	// asks again once the reviews change, and every few minutes. The work goes on when the
	// answer leaves this out.
	Approval string `json:"approval,omitempty"`
	// PageReview allows a writer to satisfy this hold on the page for this exact submission.
	PageReview bool `json:"page_review,omitempty"`
	// ApprovalFiles are exact paths to show first while Approval holds this change.
	ApprovalFiles []string `json:"approval_files,omitempty"`
	// Checks are names of checks in trib.yaml that the work has to pass before it lands,
	// besides the usual ones. It is then tested by itself.
	Checks []string `json:"checks,omitempty"`
}

// PromotionRequest asks a hook about a change to one destination. The same
// request may arrive again, including after the watcher restarts.
type PromotionRequest struct {
	Version int    `json:"version"`
	Event   string `json:"event"` // promotion
	Repo    string `json:"repo"`
	Branch  string `json:"branch"`
	Stage   string `json:"stage"`
	From    string `json:"from"` // empty if unknown
	Commit  string `json:"commit"`
	Config  string `json:"config"` // Git blob ID of the policy in force
}

// PromotionVerdict is the decision after decoding a hook response.
type PromotionVerdict string

const (
	PromotionPassed     PromotionVerdict = "passed"
	PromotionFailed     PromotionVerdict = "failed"
	PromotionPending    PromotionVerdict = "pending"
	PromotionUnanswered PromotionVerdict = "unanswered"
)

// PromotionAnswer is the wire format used by Go adapters. Use Verdict
// for the decision, including when there is no valid answer.
type PromotionAnswer struct {
	Passed  *bool  `json:"passed,omitempty"`
	Pending bool   `json:"pending,omitempty"`
	Reason  string `json:"reason,omitempty"`
	// Needs has each thing that the verdict depends on, if there are several.
	Needs []PromotionNeed `json:"needs,omitempty"`
}

// PromotionNeed is one thing that has to be so before a commit can go somewhere. trib only shows
// it. The verdict alone decides.
type PromotionNeed struct {
	Name  string    `json:"name"`
	State NeedState `json:"state"`
	// Reason says what it waits for, and whether somebody has to do anything.
	Reason  string     `json:"reason,omitempty"`
	Started *time.Time `json:"started,omitempty"` // if it is running
}

// NeedState is how far one need has got.
type NeedState string

const (
	NeedWaiting NeedState = "waiting"
	NeedRunning NeedState = "running"
	NeedPassed  NeedState = "passed"
	NeedFailed  NeedState = "failed"
)
