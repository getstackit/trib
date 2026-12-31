package server

import (
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

func TestPageVersionIsAboutTheFiles(t *testing.T) {
	version := func(files map[string]string) string {
		m := fstest.MapFS{}
		for name, text := range files {
			m[name] = &fstest.MapFile{Data: []byte(text)}
		}
		v, err := pageVersion(m)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	was := version(map[string]string{"index.html": "a", "page.js": "b"})
	if same := version(map[string]string{"page.js": "b", "index.html": "a"}); same != was {
		t.Errorf("the same files are %s and %s", was, same)
	}
	for name, files := range map[string]map[string]string{
		"changed": {"index.html": "a", "page.js": "c"},
		"renamed": {"index.html": "a", "river.js": "b"},
		"added":   {"index.html": "a", "page.js": "b", "river.js": ""},
	} {
		if version(files) == was {
			t.Errorf("%s files are the same version", name)
		}
	}
}

func TestDeskRetainsOnlyFreshDecisionsUntilTheWatcherCatchesUp(t *testing.T) {
	var d desk[string]
	now := time.Now()
	distinct := func(string) bool { return false }
	d.put("expired", now.Add(-time.Hour), distinct)
	d.put("old", now, distinct)
	d.put("next", now, func(s string) bool { return s == "old" })
	if got := d.pending(); !slices.Equal(got, []string{"next"}) || d.open() {
		t.Fatalf("pending %v, open %v", got, d.open())
	}
	d.take()[0] = "changed"
	if !d.open() || !slices.Equal(d.take(), []string{"next"}) {
		t.Fatal("a poll must leave a copy for the next one")
	}
}
