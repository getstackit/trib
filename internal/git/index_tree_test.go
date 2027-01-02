package git

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestIndexTreeIDMatchesGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			dir := t.TempDir()
			git := func(input string, args ...string) string {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir, cmd.Stdin = dir, strings.NewReader(input)
				data, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%v: %s (%v)", args, data, err)
				}
				return strings.TrimSuffix(string(data), "\n")
			}
			git("", "init", "-q", "--object-format="+format)
			blob := git("content", "hash-object", "-w", "--stdin")
			check := func() {
				t.Helper()
				listing := git("", "ls-files", "-z", "--stage")
				want := git("", "write-tree")
				if got, ok := IndexTreeID(listing, len(blob)); !ok || got != want {
					t.Fatalf("tree %q, want %q for %q", got, want, listing)
				}
			}
			check()
			// Include names sorting on both sides of the slash after "src".
			var entries strings.Builder
			for _, path := range []string{"src/a/deep/file", "src.ext", "src2", "src/a.c", "src/a/tab\tand\nnewline", "src/ä", ".gitignore"} {
				entries.WriteString("100644 " + blob + "\t" + path + "\x00")
			}
			// Close several levels at once, then reuse the space for siblings.
			for i := range 100 {
				fmt.Fprintf(&entries, "100644 %s\tpackages/%03d/internal/source/long-file-name.go\x00", blob, i)
			}
			entries.WriteString("100755 " + blob + "\tsrc/tool\x00120000 " + blob + "\tlink\x00160000 " + strings.Repeat("1", len(blob)) + "\tdeps/project\x00")
			git(entries.String(), "update-index", "-z", "--index-info")
			check()
		})
	}
}

func TestIndexTreeIDFallsBack(t *testing.T) {
	id := strings.Repeat("1", 40)
	entry := "100644 " + id + " 0\t"
	for _, listing := range []string{
		entry + "a", entry + "a\x00" + entry + "a\x00", entry + "b\x00" + entry + "a\x00", entry + "../x\x00", entry + ".git/config\x00",
		entry + "a\x00" + entry + "a/b\x00",
		"100644 " + id + " 1\tfile\x00", "040000 " + id + " 0\tdir/\x00", "100644 bad 0\tfile\x00",
	} {
		if _, ok := IndexTreeID(listing, 40); ok {
			t.Errorf("accepted %q", listing)
		}
	}
}

func BenchmarkIndexTreeID(b *testing.B) {
	var rows strings.Builder
	id := strings.Repeat("1", 40)
	for i := range 2000 {
		fmt.Fprintf(&rows, "100644 %s 0\tpackages/%03d/internal/source/file%03d.go\x00", id, i/20, i%20)
	}
	entries := rows.String()
	b.ReportAllocs()
	for b.Loop() {
		if _, ok := IndexTreeID(entries, len(id)); !ok {
			b.Fatal("invalid listing")
		}
	}
}
