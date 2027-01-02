package engine

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

var publicationCases = flag.String("sim.publication", "", "Publication counterexamples from script/formal")
var publicationTrace = flag.String("sim.publicationTrace", "", "write event publication observations")

type publicationCase struct {
	Fault   string
	Actions []string
}

type publicationRow struct {
	Action  string
	Log     []string
	Failed  bool
	Receipt bool
}

func TestPublicationCounterexamples(t *testing.T) {
	publicationFaults(t)
	cases := []publicationCase{
		{"compact", []string{"LostReply", "Compact", "Compact", "Retry"}},
		{"mirror", []string{"MirrorFailure", "Retry"}},
		{"ancestry", []string{"LostReply", "Other", "Refresh", "ReadFailure", "Retry"}},
		{"forget", []string{"MirrorFailure", "Refresh", "Other", "Retry"}},
		{"assume", []string{"Rejected", "Other", "Retry"}},
	}
	if *publicationCases != "" {
		cases = nil
		if err := json.Unmarshal([]byte(*publicationCases), &cases); err != nil || len(cases) == 0 {
			t.Fatalf("invalid Publication schedules: %v", err)
		}
	}
	for _, c := range cases {
		t.Run(c.Fault, func(t *testing.T) { replayPublication(t, c.Actions) })
	}
}

var publicationSample = flag.String("sim.publicationSample", "", "one encoded publication schedule")

// Decode bytes into enabled actions only. Drop disabled choices so
// deleting bytes while shrinking never requires a special repair pass.
func publicationSchedule(code []byte) []string {
	if len(code) == 0 {
		code = []byte{0}
	}
	first := []string{"LostReply", "MirrorFailure", "Rejected"}[code[0]%3]
	actions := []string{first}
	dirty, seen := first != "Rejected", false
	var others, cuts, failures int
	for _, b := range code[1:] {
		switch b % 4 {
		case 0:
			if others < 4 {
				actions = append(actions, "Other")
				others++
				dirty = true
			}
		case 1:
			if cuts < 4 {
				actions = append(actions, "Compact")
				cuts++
				dirty = true
			}
		case 2:
			if dirty {
				actions = append(actions, "Refresh")
				seen = true
				dirty = false
			}
		case 3:
			if seen && cuts == 0 && failures < 4 {
				actions = append(actions, "ReadFailure")
				failures++
			}
		}
	}
	return append(actions, "Retry")
}

func TestPublicationTrace(t *testing.T) {
	if *publicationTrace == "" {
		t.Skip("use script/formal --trace Publication")
	}
	publicationFaults(t)
	var traces [][]publicationRow
	cases := [][]string{
		{"MirrorFailure", "Other", "Retry"},
		{"LostReply", "Refresh", "ReadFailure", "Other", "Retry"},
		{"Rejected", "Other", "Refresh", "ReadFailure", "Retry"},
		{"LostReply", "Compact", "Retry"},
		{"Rejected", "Compact", "Retry"},
		{"Rejected", "Retry"},
	}
	if *publicationSample != "" {
		code, err := hex.DecodeString((*publicationSample)[1:])
		if err != nil {
			t.Fatal(err)
		}
		cases = [][]string{publicationSchedule(code)}
	} else {
		rng := rand.New(rand.NewPCG(14, 83))
		n := 8
		if *traceNightly {
			n = 48
		}
		for range n {
			var code [13]byte
			for i := range code {
				code[i] = byte(rng.Uint32())
			}
			cases = append(cases, publicationSchedule(code[:]))
		}
	}
	for _, actions := range cases {
		t.Log(actions)
		traces = append(traces, replayPublication(t, actions))
	}
	data, err := json.Marshal(traces)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(*publicationTrace, data, 0600); err != nil {
		t.Fatal(err)
	}
}

// Use real Git for the lease and the ancestry test. Lose the reply only
// after a successful push and keep the immediate recovery fetch offline.
func publicationFaults(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	const wrapper = `#!/bin/sh
case "$PUBLICATION_FAULT:$1" in
    MirrorFailure:update-ref|ReadFailure:merge-base|Rejected:push|Rejected:fetch|LostReply:fetch) exit 128 ;;
    LostReply:push) "$REAL_GIT" "$@"; exit 128 ;;
esac
exec "$REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL_GIT", git)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("GIT_REPLACE_REF_BASE", "refs/replace/") // bypass the loose-object ancestry shortcut
}

func replayPublication(t *testing.T, actions []string) []publicationRow {
	t.Helper()
	a, b := shareFixture(t, newSerialFixture(t))
	a.useGitTransport()
	ctx := t.Context()
	r := newRecorder(a.repo, "main")
	r.record(Event{Kind: "one"})
	flush := func(action string) error {
		t.Setenv("PUBLICATION_FAULT", action)
		err := r.flush(ctx, nil)
		t.Setenv("PUBLICATION_FAULT", "")
		return err
	}
	var rows []publicationRow
	want := []string{}
	for _, action := range actions {
		var err error
		switch action {
		case "Compact":
			// A new writer knows only the fetched history. Force the same
			// threshold as TestReadersAcrossCompactions without filler events.
			writer := newEventLog(b.repo, "main")
			if _, err := writer.read(); err != nil {
				t.Fatal(err)
			}
			writer.since = 2 * keepEvents
			err = writer.add(ctx, []Event{{Kind: "compact"}}, nil)
			want = append(want, "compact")
		case "Other":
			err = newEventLog(b.repo, "main").add(ctx, []Event{{Kind: "other"}}, nil)
			want = append(want, "other")
		case "LostReply", "MirrorFailure", "Rejected":
			err = flush(action)
			if action != "Rejected" {
				want = append(want, "one")
			}
			r.record(Event{Kind: "two"})
		case "Refresh":
			err = a.repo.fetchEvents(ctx, r.log.ref)
		case "ReadFailure", "Retry":
			err = flush(action)
			if action == "Retry" {
				if !slices.Contains(want, "one") {
					want = append(want, "one")
				}
				want = append(want, "two")
			}
		default:
			t.Fatalf("unknown publication action %q", action)
		}
		got := append([]string{}, b.happened()...)
		wantError := action != "Retry" && action != "Other" && action != "Compact" && action != "Refresh"
		if !slices.Equal(got, want) || (err != nil) != wantError {
			t.Fatalf("%s: remote %v, want %v, flush error %v", action, got, want, err)
		}
		fresh := newEventLog(b.repo, "main")
		visible, readErr := fresh.read()
		if readErr != nil {
			t.Fatal(readErr)
		}
		for _, event := range visible {
			if event.Receipts != nil {
				t.Fatal("internal receipt in visible events")
			}
		}
		rows = append(rows, publicationRow{action, got, err != nil, fresh.metadata[receiptKey+r.log.sender] != ""})
	}
	return rows
}

// All proposals have the same parent and include the previous pending
// events. A receipt from an earlier successful flush is not a match.
// Only the accepted prefix may be skipped when the writer retries.
func TestCompactedPublicationChoice(t *testing.T) {
	publicationFaults(t)
	names := []string{"one", "two", "three"}
	for winner, label := range []string{"none", "first", "second", "third"} {
		t.Run(label, func(t *testing.T) {
			a, b := shareFixture(t, newSerialFixture(t))
			a.useGitTransport()
			ctx := t.Context()
			r := newRecorder(a.repo, "main")
			r.record(Event{Kind: "prior"})
			if err := r.flush(ctx, nil); err != nil {
				t.Fatal(err)
			}
			for i, name := range names {
				r.record(Event{Kind: EventKind(name)})
				fault := "Rejected"
				if i+1 == winner {
					fault = "LostReply"
				}
				t.Setenv("PUBLICATION_FAULT", fault)
				if err := r.flush(ctx, nil); err == nil {
					t.Fatal("expected uncertain push")
				}
				t.Setenv("PUBLICATION_FAULT", "")
			}
			if len(r.log.unsure) != len(names) {
				t.Fatalf("expected three unresolved proposals, got %d", len(r.log.unsure))
			}
			want := append([]string{"prior"}, names[:winner]...)
			if got := b.happened(); !slices.Equal(got, want) {
				t.Fatalf("before cut: got %v, want %v", got, want)
			}
			compactor := newRecorder(b.repo, "main")
			if _, err := compactor.log.read(); err != nil {
				t.Fatal(err)
			}
			compactor.log.since = 2 * keepEvents
			compactor.record(Event{Kind: "cut"})
			if err := compactor.flush(ctx, nil); err != nil {
				t.Fatal(err)
			}
			if compactor.log.cut == 0 {
				t.Fatal("expected a new log root")
			}
			if err := r.flush(ctx, nil); err != nil {
				t.Fatal(err)
			}
			want = append(append(want, "cut"), names[winner:]...)
			if got := b.happened(); !slices.Equal(got, want) {
				t.Fatalf("after retry: got %v, want %v", got, want)
			}
		})
	}
}
