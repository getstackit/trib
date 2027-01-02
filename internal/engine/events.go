package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"miren.dev/proof/constrain"

	"github.com/getstackit/trib/internal/held"
	"github.com/getstackit/trib/internal/protocol"
)

// Whatever happens to a branch is written down as a series of events. Like all that trib
// says, they travel through the repository: a ref leads to the newest ones, in a commit
// whose parent has the ones before. A push only gets there if it adds to what is there, so
// two machines can't write over each other's events, and everybody sees them in one order.
//
// The state of the queue and of the stages follows from them: each event also has what it
// changed in those reports. The refs that hold the reports are there so that nobody has to
// go through all events to know how things are, and get there in the same push.

// EventKind identifies a recorded action. Readers may encounter new kinds.
type EventKind string

// Event is something that happened. It never changes afterwards.
type Event struct {
	N    int64     `json:"n"` // its place among the events of the branch; later ones have higher numbers
	Time time.Time `json:"time"`
	Kind EventKind `json:"kind"`
	// The rest depends on the kind.
	Branch   string   `json:"branch,omitempty"` // the work it is about
	Commit   string   `json:"commit,omitempty"`
	Title    string   `json:"title,omitempty"`
	By       string   `json:"by,omitempty"`
	Actor    string   `json:"actor,omitempty"` // who did it, where By can be who made the work
	Agent    *Agent   `json:"agent,omitempty"` // what they did it with, if that was an agent
	Stage    string   `json:"stage,omitempty"`
	Check    string   `json:"check,omitempty"`
	Checks   []string `json:"checks,omitempty"`
	Tests    []string `json:"tests,omitempty"`    // those that failed in a check
	Files    []string `json:"files,omitempty"`    // those that work conflicts in
	Muted    []string `json:"muted,omitempty"`    // those that failed in one that passed, as they are muted
	Evidence string   `json:"evidence,omitempty"` // the commit that proves a skipped check, if one does yet
	Why      string   `json:"why,omitempty"`
	Reason   Reason   `json:"reason,omitempty"` // the same for programs, where Why has one
	Worker   string   `json:"worker,omitempty"` // the worker for this attempt, if known
	Seconds  float64  `json:"seconds,omitempty"`
	Try      int      `json:"try,omitempty"` // which run of the check it is, for that landing run or for the stage and its commit

	Depot []DepotActivity `json:"depot,omitempty"`

	Memory   Memory   `json:"memory,omitempty"`  // the most that a check needed
	Among    int      `json:"among,omitempty"`   // how many commits, or pieces of work, it is one of
	Commits  []string `json:"commits,omitempty"` // others that it deals with
	Branches []string `json:"branches,omitempty"`
	ID       string   `json:"id,omitempty"` // of a promotion, pull request or landing request
	State    string   `json:"state,omitempty"`
	URL      string   `json:"url,omitempty"`
	// Pulls are the pull requests that landed work came from, with who approved them.
	Pulls []LandedPull `json:"pulls,omitempty"`

	StageAttempt int64 `json:"stage_attempt,omitempty"` // n of the stage-checking event
	Automatic    bool  `json:"automatic,omitempty"`     // known to be automatic, see EVENTS.md
	// Landing is the landing that work is on: all from being handed over once until it lands, comes
	// back or is withdrawn. Landings has those of all the work in a run.
	Landing  string   `json:"landing,omitempty"`
	Landings []string `json:"landings,omitempty"`
	Run      string   `json:"run,omitempty"`     // the landing run that it was a step of, see Run
	Checked  []string `json:"checked,omitempty"` // the runs that passed with this work before, so this one can land it
	From     string   `json:"from,omitempty"`    // the run that failed and was split into this one
	Base     string   `json:"base,omitempty"`    // the commit that a run put its work on
	// Changes has what else is different from then on in each report, by its ref without
	// "refs/trib/".
	Changes map[string][]edit `json:"changes,omitempty"`
	// Writers has who speaks for a report from then on, by the same names.
	Writers map[string]Writer `json:"writers,omitempty"`
	// Known has what the events that are gone said about the refs, where the log was cut short.
	Known *knownWork `json:"known,omitempty"`

	// Receipts survive a new log root, which has no Git ancestry to check.
	Receipts map[string]int64 `json:"receipts,omitempty"`

	prior  *invalidations // disproofs known before this pending change
	lease  *reportLease   // publish only against the report we read
	about  string         // the ref of a report, if that changed
	now    []byte         // new report, or a disposable first heartbeat alongside claims
	part   string         // the report it belongs to. It isn't written down once a newer writer has that
	must   bool           // nothing alongside may get there in that case either
	claims string         // what this writer wants to speak for
	once   int64          // tells it from all others of this process, so that it isn't written down twice
}

// The kinds of events. EVENTS.md says when each is written, and with what. More can come, so readers have to put up with ones they don't know.
const (
	// Noted is an event that only matters for what it changes in a report. It isn't shown.
	Noted = "noted"

	// About work that hasn't landed. Commit is the newest one on its branch.
	WorkStarted    = "work-started" // it was announced
	WorkPushed     = "work-pushed"
	WorkHandedOver = "work-handed-over"
	WorkDropped    = "work-dropped"
	WorkGone       = "work-gone"      // the branch was deleted, or the target has all of it
	WorkWithdrawn  = "work-withdrawn" // its landing is over without an answer, for what Why says
	WorkChecking   = "work-checking"
	WorkHeld       = "work-held"
	WorkReleased   = "work-released" // it no longer has to wait
	asideState     = "aside"         // of held work that trib got no answer about
	WorkReturned   = "work-returned"
	RunStarted     = "run-started" // with all of the work in Branches, Commits and Landings
	RunEnded       = "run-ended"   // without landing anything itself; State has how, and Checks what failed
	// By put it before all other work.
	WorkPrioritized = "work-prioritized"
	PullOpened      = "pull-opened"
	PullReviewed    = "pull-reviewed"
	PullClosed      = "pull-closed"

	// About the branch itself.
	WorkLanded         = "work-landed"
	CommitPushed       = "commit-pushed" // without trib
	CommitReverted     = "commit-reverted"
	CommitsQuarantined = "commits-quarantined"
	CommitsPutBack     = "commits-put-back"
	QuarantineEnded    = "quarantine-ended"
	LineStopped        = "line-stopped"
	LineStarted        = "line-started"
	QueuePaused        = "queue-paused"  // By did; State has what, landing or new
	QueueResumed       = "queue-resumed" // the same
	LandingStuck       = "landing-stuck"
	LandingUnstuck     = "landing-unstuck"
	BranchesDeleted    = "branches-deleted" // Branches landed a while ago, and were at Commits

	// About a stage and its checks. A check with a branch is about whether that work can land.
	StageChecking      = "stage-checking"
	CheckStarted       = "check-started"
	CheckPassed        = "check-passed"
	CheckFailed        = "check-failed"
	CheckSkipped       = "check-skipped"
	CheckInterrupted   = "check-interrupted" // after Seconds, for what Why says. It starts again
	CheckStopped       = "check-stopped"     // after Seconds, for what Why says. It doesn't go on
	StagePassed        = "stage-passed"      // its tag moved
	StageFailed        = "stage-failed"
	StageStuck         = "stage-stuck"
	StageUnstuck       = "stage-unstuck"
	EvidenceDisproved  = "evidence-disproved" // Check passed on Commit, but not from nothing
	SearchStarted      = "search-started"
	SearchAnswered     = "search-answered"
	EnvironmentChanged = "environment-changed"
	PromotionChanged   = "promotion-changed" // State has what it is now
	HotfixLanded       = "hotfix-landed"     // on its own branch; Checks has what it skipped, and Why the reason

	// About settings in trib.yaml that trib watch is too old for.
	SettingsSkipped = "settings-skipped"
	SettingsKnown   = "settings-known" // it knows all of them again
)

// eventLog is what a process has read of the events of a branch.
type eventLog struct {
	repo Repo
	ref  string

	sender   string        // unique to one recorder, which serializes its flushes
	writer   *Writer       // nil unless this is trib watch
	replayed atomic.Uint64 // fetched changes to disproofs, independent of our own publications

	mu      sync.Mutex
	tip     string                    // the commit that has the newest of these
	said    map[string]any            // what the reports say as far as the writer knows
	others  bool                      // someone else added events since those were compared
	future  map[string]futureActivity // first local observation of a future timestamp
	unsure  []sentEvents              // pushes to reconcile with the fetched log
	written map[int64]bool            // the events that such a push did bring, by once
	eventHistory
}

func _() {
	var l eventLog
	constrain.GuardedBy(&l.tip, &l.mu)
	constrain.GuardedBy(&l.said, &l.mu)
	constrain.GuardedBy(&l.others, &l.mu)
	constrain.GuardedBy(&l.unsure, &l.mu)
	constrain.GuardedBy(&l.future, &l.mu)
	constrain.GuardedBy(&l.written, &l.mu)
	constrain.GuardedBy(&l.eventHistory, &l.mu)
}

func newEventLog(repo Repo, branch string) *eventLog {
	return &eventLog{repo: repo, ref: protocol.Events + branch, said: map[string]any{}, eventHistory: newEventHistory()}
}

// read takes in what was fetched since the last time, and returns all there is. Nobody may
// change that.
func (l *eventLog) read() ([]Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.catchUp()
	return l.events, err
}

func (l *eventLog) catchUp() error {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	held.Must(&l.mu)
	tip, err := l.repo.ref(l.ref)
	if err != nil || tip == l.tip {
		return err
	}
	if tip == "" {
		l.clear()
		return nil
	}
	added, err := l.repo.eventsSince(l.tip, tip)
	if err != nil && l.tip != "" {
		// What was read before may be gone since the log was cut short.
		l.clear()
		added, err = l.repo.eventsSince("", tip)
	}
	if err != nil {
		return err
	}
	if err := l.take(added); err != nil {
		l.clear()
		return err
	}
	for _, e := range added {
		for name := range e.Changes {
			if strings.HasPrefix(name, invalidationName("")) {
				l.replayed.Add(1)
			}
		}
	}
	l.tip, l.others = tip, true
	return nil
}

// knownWork returns what all events said about the refs they come from, also those that are gone.
func (l *eventLog) knownWork() (*knownWork, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.catchUp(); err != nil {
		return nil, err
	}
	return l.known.clone(), nil
}

func (l *eventLog) clear() {
	constrain.Holds(func() *sync.Mutex { return &l.mu })
	l.tip, l.eventHistory = "", newEventHistory()
}

// Events returns what happened to a branch, oldest first, as of the last fetch. Nobody may
// change that.
func (t *Reader) Events(branch string) ([]Event, error) {
	t.reading.mu.Lock()
	defer t.reading.mu.Unlock()
	if t.reading.log == nil || t.reading.log.ref != protocol.Events+branch {
		t.reading.log = newEventLog(t.repo, branch)
	}
	return t.reading.log.read()
}

// StreamEvents delivers the current history (even if empty), oldest first.
// With a positive interval it then polls for new events until cancellation.
// The callback must treat the log as read-only.
func (t *Trib) StreamEvents(ctx context.Context, branch string, every time.Duration, emit func([]Event) error) error {
	if shared, err := t.repo.hasRemote(); err != nil {
		return err
	} else if !shared {
		return fmt.Errorf("there is no %s, and only what happens to a shared branch is written down", remoteName)
	}
	last, news := int64(0), (*ear)(nil)
	if every > 0 {
		listening, stop := context.WithCancel(ctx)
		defer stop()
		news = t.hearChanges(listening, branch, "")
	}
	for first := true; ; first = false {
		if first {
			if _, _, err := t.sync(ctx, branch); err != nil {
				return err
			}
		} else if err := t.repo.fetchEvents(ctx, protocol.Events+branch); err != nil && ctx.Err() == nil {
			return err
		}
		events, err := t.Events(branch)
		if err != nil {
			return err
		}
		// Walk back from the newest event so an idle poll only checks one.
		start := len(events)
		for start > 0 && events[start-1].N > last {
			start--
		}
		events = events[start:]
		if len(events) > 0 {
			last = events[len(events)-1].N
		}
		if first || len(events) > 0 {
			if err := emit(events); err != nil {
				return err
			}
		}
		if every <= 0 {
			return nil
		}
		if news.pause(ctx, every); ctx.Err() != nil {
			return nil
		}
	}
}
