package git

import (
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
		"100644 " + id + " 1\tfile\x00", "040000 " + id + " 0\tdir/\x00", "100644 bad 0\tfile\x00",
	} {
		if _, ok := IndexTreeID(listing, 40); ok {
			t.Errorf("accepted %q", listing)
		}
	}
}
