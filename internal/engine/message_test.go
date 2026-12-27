package engine

import (
	"reflect"
	"testing"
)

func TestMessagesOfWhatLanded(t *testing.T) {
	a, _ := twoMachines(t)
	a.git("switch", "-q", "-c", "work/total", "origin/main")
	a.write("cart.go", "package cart\n")
	a.git("add", ".")
	a.git("commit", "-q", "-m", "Add a total", "-m", "It counts all lines.\nNote: tax isn't in it.\n\n- one\n- two",
		"-m", "Co-Authored-By: Ann <ann@example.com>\nTrib-Evidence: test passed key=k1 run=1s\nTrib-Evidence: vet passed key=k2 run=1s\nTrib-Evidence: test passed key=k3 run=1s")
	total := a.git("rev-parse", "HEAD")
	a.write("tax.go", "package cart\n")
	a.git("add", ".")
	a.git("commit", "-q", "-m", "Add a tax")
	tax := a.git("rev-parse", "HEAD")
	a.git("switch", "-q", "main")
	a.git("merge", "-q", "--no-ff", "-m", "Total and tax", "-m", "Trib-Landed: work/total", "work/total")
	a.git("push", "-q", "origin", "main")

	about := Message{SHA: total, Title: "Add a total", Body: "It counts all lines.\nNote: tax isn't in it.\n\n- one\n- two", Evidence: []string{"test", "vet"}}
	for of, want := range map[string][]Message{
		a.git("rev-parse", "HEAD"): {{SHA: tax, Title: "Add a tax"}, about},
		total:                      {about},
	} {
		if got, err := a.Messages(t.Context(), "main", of); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v, %v\nwant %+v", of, got, err, want)
		}
	}

	// As with its code, what is on no branch isn't for everybody who sees the page.
	a.git("commit", "-q", "--allow-empty", "-m", "A secret")
	for _, of := range []string{a.git("rev-parse", "HEAD"), "HEAD", "--output=x", ""} {
		if got, err := a.Messages(t.Context(), "main", of); err == nil {
			t.Errorf("%q: got %+v", of, got)
		}
	}
}
