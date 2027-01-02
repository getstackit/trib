package engine

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Read the same events as BenchmarkEvents through a local Git repository.
// Start each replay with an empty reader, leaving the OS and Git answer
// caches warm. An unchanged tip measures the cost of polling that reader.
func BenchmarkGitReplay(b *testing.B) {
	for _, n := range []int{1000, 2 * keepEvents} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			repo := Repo{Dir: b.TempDir()}
			if _, err := repo.run("init", "-q"); err != nil {
				b.Fatal(err)
			}
			log, history := benchmarkHistory(b, n)
			if n == 2*keepEvents {
				b.Run("compacted", func(b *testing.B) {
					log.mu.Lock()
					added := []Event{{Kind: CheckStarted, N: log.last + 1}}
					events := log.shorten(added, log.state)
					log.mu.Unlock()
					benchmarkReplay(b, repo, events, len(events), keepEvents)
				})
			}
			b.Run("batched", func(b *testing.B) { benchmarkReplay(b, repo, history, 50, n) })
		})
	}
}

func benchmarkReplay(b *testing.B, repo Repo, history []Event, batch, want int) {
	b.Helper()
	pack := objectBatch{repo: repo}
	var parents []string
	var size int
	for len(history) > 0 {
		n := min(batch, len(history))
		data, err := json.Marshal(history[:n])
		if err != nil {
			b.Fatal(err)
		}
		size += len(data)
		parents = []string{pack.commit(progressSubject, string(data), parents...)}
		history = history[n:]
	}
	if err := pack.store(b.Context()); err != nil {
		b.Fatal(err)
	}
	reader := newEventLog(repo, "main")
	if _, err := repo.run("update-ref", reader.ref, parents[0]); err != nil {
		b.Fatal(err)
	}
	check := func(b *testing.B, log *eventLog) {
		events, err := log.read()
		if err != nil || len(events) != want {
			b.Fatalf("read %d events, want %d: %v", len(events), want, err)
		}
	}
	check(b, reader)
	b.Run("replay", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(size))
		for b.Loop() {
			check(b, newEventLog(repo, "main"))
		}
		b.ReportMetric(float64(size), "bytes/log")
	})
	b.Run("unchanged", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			check(b, reader)
		}
	})
}

// Build a local status snapshot without a network fetch or command execution.
// Vary the number of configured checks independently of event history.
func BenchmarkStageSnapshot(b *testing.B) {
	for _, count := range []int{10, 100} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			repo := Repo{Dir: b.TempDir()}
			if err := os.CopyFS(repo.Dir, os.DirFS(filepath.Join(templates(), "work"))); err != nil {
				b.Fatal(err)
			}
			var settings strings.Builder
			settings.WriteString("checks:\n")
			var names []string
			for i := range count {
				name := fmt.Sprintf("check-%d", i)
				names = append(names, name)
				fmt.Fprintf(&settings, "  %s: echo %d\n", name, i)
			}
			fmt.Fprintf(&settings, "stages:\n  - name: fast\n    checks: [%s]\n", strings.Join(names, ", "))
			if err := firstCheckout(b.Context(), repo, []byte(settings.String())); err != nil {
				b.Fatal(err)
			}
			reader := newTrib(repo, nil, io.Discard)
			b.ReportAllocs()
			for b.Loop() {
				snap, err := reader.snapshot("main", "main", false)
				if err != nil {
					b.Fatal(err)
				}
				if len(snap.Stages) != 1 || len(snap.Stages[0].Checks) != count {
					b.Fatal("incomplete stage")
				}
			}
		})
	}
}

// Every stage has reached the same head. A status refresh needs one walk
// of its evidence, regardless of the number of stages.
func BenchmarkMultiStageSnapshot(b *testing.B) {
	repo := Repo{Dir: b.TempDir()}
	if _, err := repo.run("init", "-qb", "main"); err != nil {
		b.Fatal(err)
	}
	settings := "checks: {a: echo a, b: echo b, c: echo c}\nstages: [{name: fast, checks: [a]}, {name: soak, checks: [b]}, {name: last, checks: [c]}]\n"
	if err := firstCheckout(b.Context(), repo, []byte(settings)); err != nil {
		b.Fatal(err)
	}
	var history fixtureHistory
	ref := "refs/heads/main"
	for i := range 500 {
		next := fmt.Sprintf("refs/heads/step-%d", i%2)
		history.commit(next, ref, fmt.Sprintf("change %d\n\nTrib-Evidence: a passed key=k%d run=1s", i, i))
		ref = next
	}
	if _, err := repo.commands().Input(b.Context(), history.String(), "fast-import", "--quiet", "--date-format=now"); err != nil {
		b.Fatal(err)
	}
	for _, stage := range []string{"fast", "soak", "last"} {
		if _, err := repo.run("tag", "confidence/"+stage, ref); err != nil {
			b.Fatal(err)
		}
	}
	reader := newTrib(repo, nil, io.Discard)
	b.ReportAllocs()
	for b.Loop() {
		snap, err := reader.snapshot("step-1", ref, false)
		if err != nil || len(snap.Stages) != 3 || len(snap.Stages[0].Timings) != keepTimings {
			b.Fatalf("incomplete snapshot: %v", err)
		}
	}
}

// A queue refresh compares each tip with the same large set of landed passes.
func BenchmarkQueueEvidence(b *testing.B) {
	repo := Repo{Dir: b.TempDir()}
	if _, err := repo.run("init", "-qb", "main"); err != nil {
		b.Fatal(err)
	}
	settings := "checks: {build: echo build}\nstages: [{name: fast, checks: [build]}]\n"
	if err := firstCheckout(b.Context(), repo, []byte(settings)); err != nil {
		b.Fatal(err)
	}
	var history fixtureHistory
	base := "refs/heads/main"
	for i := range 500 {
		var message strings.Builder
		fmt.Fprintf(&message, "change %d\n", i)
		for j := range 10 {
			fmt.Fprintf(&message, "\nTrib-Evidence: build passed key=k%d-%d run=1s", i, j)
		}
		next := fmt.Sprintf("refs/heads/step-%d", i%2)
		history.commit(next, base, message.String())
		base = next
	}
	const tips = 12
	for i := range tips {
		history.commit(fmt.Sprintf("refs/trib/branches/work-%d", i), base, fmt.Sprintf("work %d", i))
		history.write("file", fmt.Sprint(i))
	}
	if _, err := repo.commands().Input(b.Context(), history.String(), "fast-import", "--quiet", "--date-format=now"); err != nil {
		b.Fatal(err)
	}
	reader := newTrib(repo, nil, io.Discard)
	b.ReportAllocs()
	for b.Loop() {
		s, err := reader.snapshot("main", base, true)
		if err != nil || len(s.Queue.Branches) != tips || len(s.Queue.Branches[0].Unproven) != 1 {
			b.Fatalf("incomplete queue: %v", err)
		}
	}
}

// Only the watched branch matters among a developer's local branches.
func BenchmarkSnapshotBranches(b *testing.B) {
	for _, n := range []int{0, 200, 600} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			repo := Repo{Dir: b.TempDir()}
			if _, err := repo.run("init", "-qb", "main"); err != nil {
				b.Fatal(err)
			}
			settings := "checks: {build: echo build}\nstages: [{name: fast, checks: [build]}]\n"
			if err := firstCheckout(b.Context(), repo, []byte(settings)); err != nil {
				b.Fatal(err)
			}
			head, err := repo.commit("refs/heads/main")
			if err != nil {
				b.Fatal(err)
			}
			var refs strings.Builder
			for i := range n {
				fmt.Fprintf(&refs, "create refs/heads/work/%d %s\n", i, head)
			}
			if _, err := repo.commands().Input(b.Context(), refs.String(), "update-ref", "--stdin"); err != nil {
				b.Fatal(err)
			}
			reader := newTrib(repo, nil, io.Discard)
			b.ReportAllocs()
			for b.Loop() {
				s, err := reader.snapshot("main", "refs/heads/main", false)
				if err != nil || s.Commits[0].SHA != head {
					b.Fatalf("wrong snapshot: %v", err)
				}
			}
		})
	}
}
