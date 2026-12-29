package main

import (
	"os"
	"testing"
)

// The page can't ask Go what a place is called, so it has a copy.
func TestThePageHasTheNamesOfPlaces(t *testing.T) {
	script, err := os.ReadFile("../web/names.js")
	if err != nil {
		t.Fatal(err)
	}
	if string(script) != names() {
		t.Error("web/names.js isn't what internal/engine/places.go says, run go generate ./internal/ui")
	}
}
