package engine

import "testing"

func TestLiteralInputsMatchGit(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{".gitignore", "src/.gitattributes", "src/lib/.gitignore", "src/lib/main.go", "src/lib/tab\tand\nnewline", "src/library/unrelated", "src/test", "other"} {
		f.write(name, "")
	}
	f.git("commit", "-qm", "files")
	tree := f.git("rev-parse", "HEAD^{tree}")
	for _, paths := range [][]string{{"src/lib"}, {"src/lib/main.go", "other"}, {"src", "other"}, {"missing"}, {"src/lib", "absent"}, {"src/lib/tab\tand\nnewline"}, {"src/lib", "src/lib/main.go"}} {
		want, why, err := f.repo.selectFiles(tree, paths, nil, false, subsetCache{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, note, err := f.repo.only(tree, paths, nil, subsetCache{}, nil)
		if err != nil || got != want || note != why {
			t.Errorf("%q: got %s %q %v, want %s %q", paths, got, note, err, want, why)
		}
	}
}

func TestBatchedInputsMatchSeparateIndexes(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"api/.gitignore", "api/x", "web/y", "mise.toml", "nested/mise.toml"} {
		f.write(name, "")
	}
	tree := f.git("write-tree")
	indexes := fileIndexes{}
	defer indexes.close()
	for _, test := range []struct{ paths, always []string }{
		{[]string{"api/*"}, []string{"**/mise.toml"}},
		{[]string{"web"}, []string{"**/mise.toml"}},
		{[]string{"web"}, []string{"mise.toml"}},
		{[]string{"!web"}, nil},
		{[]string{"missing/*"}, nil},
		{[]string{"web"}, nil},
	} {
		want, why, err := f.repo.only(tree, test.paths, test.always, subsetCache{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, note, err := f.repo.only(tree, test.paths, test.always, subsetCache{}, indexes)
		if err != nil || got != want || note != why {
			t.Errorf("%v: got %q %q %v, want %q %q", test, got, note, err, want, why)
		}
	}
}
