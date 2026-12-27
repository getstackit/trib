package design

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

// The library that draws code is made by hand from internal/server/viewer, and it says from what.
func TestPageHasTheLibraryOfItsSource(t *testing.T) {
	sum := sha256.New()
	for _, name := range []string{"build.mjs", "entry.mjs", "package-lock.json", "to-html.mjs"} {
		data, err := os.ReadFile("../viewer/" + name)
		if err != nil {
			t.Fatal(err)
		}
		sum.Write(data)
	}
	made, err := os.ReadFile("../web/vendor/diffs.js")
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(made), "\n")
	if from := fmt.Sprintf("%x", sum.Sum(nil))[:16]; !strings.Contains(first, from) {
		t.Errorf("web/vendor/diffs.js isn't made from what is in viewer now. Run mise run build:viewer")
	}
}
