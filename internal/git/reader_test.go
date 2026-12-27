package git

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestObjectReaderAcrossRepack(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		r := Repository{Dir: t.TempDir()}
		run := func(input string, args ...string) string {
			t.Helper()
			got, err := r.Input(t.Context(), input, args...)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		run("", "init", "-q", "--object-format="+format)
		reader := ObjectReader{Dirs: Directories{Common: filepath.Join(r.Dir, ".git")}}
		defer reader.Close()
		check := func(id, data string) {
			t.Helper()
			if kind, got, ok := reader.Read(id); !ok || kind != "blob" || string(got) != data {
				t.Fatalf("%s: wrong object for %s", format, id)
			}
		}
		data := strings.Repeat("abc\x00", 1024)
		id := run(data, "hash-object", "-w", "--stdin")
		check(id, data)
		run("", "update-ref", "refs/tags/blob", id)
		run("", "repack", "-ad")
		check(id, data)
		check(run("new", "hash-object", "-w", "--stdin"), "new")
		if _, _, ok := reader.Read(strings.Repeat("a", len(id))); ok {
			t.Fatal("found a missing object")
		}
		reader.Close()
		if reader.packs != nil {
			t.Fatal("kept the pack reader")
		}
		check(id, data)
	}
}
