package git

import (
	"strings"
	"testing"
)

func TestTreeIndexesMatchGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r := Repository{Dir: t.TempDir()}
			run := func(input string, args ...string) string {
				t.Helper()
				out, err := r.Input(t.Context(), input, args...)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			run("", "init", "-q", "--object-format="+format)
			want := map[string]string{}
			var trees []string
			save := func() {
				tree := run("", "write-tree")
				trees = append(trees, tree)
				want[tree] = run("", "ls-files", "-z", "--stage")
			}
			save()
			blob := run("one", "hash-object", "-w", "--stdin")
			run("100755 "+blob+"\t:tool\x00120000 "+blob+"\td/link\x00100644 "+blob+"\td/tab\tand\nnewline\x00", "update-index", "-z", "--index-info")
			save()
			run("160000 "+strings.Repeat("1", len(blob))+"\tmodule\x00", "update-index", "-z", "--index-info")
			save()
			got := r.TreeIndexes(t.Context(), trees)
			for tree, listing := range want {
				if rows, ok := got[tree]; !ok || rows != listing {
					t.Fatalf("%s: got %q, want %q", tree, rows, listing)
				}
			}
		})
	}
}

func TestIncompleteTreeIndexesFallBack(t *testing.T) {
	empty, _ := IndexTreeID("", 40)
	header := empty + " " + empty + "\n"
	row := ":000000 100644 " + strings.Repeat("0", 40) + " " + strings.Repeat("1", 40) + " A\x00file\x00"
	for _, out := range []string{header, header + "unexpected", header + header + ":", header + header + row, header + header + row[:len(row)-1], header + header + "trailing"} {
		if got := parseTreeIndexes(out, empty, []string{empty, empty}); got != nil {
			t.Fatalf("accepted %q", out)
		}
	}
	var out indexOutput
	if _, err := out.Write(make([]byte, maxIndexOutput+1)); err == nil || out.data.Len() != 0 {
		t.Fatal("kept oversized output")
	}
}
