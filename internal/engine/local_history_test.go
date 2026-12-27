package engine

import (
	"fmt"
	"testing"
)

func TestLandingHistoryMatchesGit(t *testing.T) {
	f := newFixture(t)
	root := f.git("rev-parse", "HEAD")
	work := f.more("work")
	message := "fix: work\n\nfix: work\n\nTrib-Landed: topic request=" + work + " waited=2 together=3\n" +
		"Trib-Reverts: abc\nTrib-Hotfix: def\nTrib-Put-Back: ghi\nTrib-Quarantined: jkl\n" +
		"Trib-Evidence: build key=abc\nTrib-Evidence: test key=abc\nTrib-Agent: codex"
	commit := func(msg string) string {
		return f.git("commit-tree", work+"^{tree}", "-p", root, "-p", work, "-m", msg)
	}
	check := func(tip string, native bool) {
		t.Helper()
		for _, args := range [][]string{
			{"log", "--first-parent", "--skip=0", "--max-count=60", "-z", historyFormat, tip},
			{"log", "--first-parent", cleanupFormat, tip},
		} {
			want, err := f.repo.run(args...)
			if err != nil {
				t.Fatal(err)
			}
			actual, ok := f.repo.localLog(args[1:])
			if ok != native || ok && utc(actual) != utc(want) {
				t.Fatalf("native %t, got %q, want %q", ok, actual, want)
			}
			got, err := f.repo.git(args...)
			if err != nil || utc(got) != utc(want) {
				t.Fatal(got, want, err)
			}
		}
	}
	tip := commit(message)
	check(tip, true)
	check(commit(message+"\n continuation"), false)
	check(commit(message+"\nTrib-Landed: duplicate request="+work), false)
	check(commit(message+"\n\nnot a trailer"), false)
	f.git("config", "trailer.separators", "=")
	check(tip, false)
	f.git("config", "--unset", "trailer.separators")
	check(tip, true)
	for range shortWalk {
		tip = f.git("commit-tree", root+"^{tree}", "-p", tip, "-m", "next")
	}
	check(tip, false)
}

func BenchmarkLandingHistory(b *testing.B) {
	r, tree := selectionTree(b, "sha1")
	tip, err := r.run("commit-tree", tree, "-m", "base")
	if err != nil {
		b.Fatal(err)
	}
	for i := range 8 {
		message := fmt.Sprintf("fix %d\n\nfix %d\n\nTrib-Landed: topic request=%s waited=2 together=3\nTrib-Evidence: build key=abc", i, i, tip)
		tip, err = r.run("commit-tree", tree, "-p", tip, "-m", message)
		if err != nil {
			b.Fatal(err)
		}
	}
	for name, args := range map[string][]string{
		"snapshot": {"log", "--first-parent", "--skip=0", "--max-count=60", "-z", historyFormat, tip},
		"cleanup":  {"log", "--first-parent", cleanupFormat, tip},
	} {
		for _, method := range []string{"git", "native"} {
			b.Run(name+"/"+method, func(b *testing.B) {
				for b.Loop() {
					if method == "git" {
						if _, err := r.run(args...); err != nil {
							b.Fatal(err)
						}
					} else if _, ok := r.localLog(args[1:]); !ok {
						b.Fatal("unexpected fallback")
					}
				}
			})
		}
	}
}
