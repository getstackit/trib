package config

import (
	"slices"
	"testing"
)

func TestPackSelection(t *testing.T) {
	c, err := Parse([]byte("packs: [go,node]\nchecks: {a: one, b: {run: one, packs: node}, c: {run: one, depot: false}}\nstages: [{name: fast, checks: [a,b,c]}]"))
	if err != nil {
		t.Fatal(err)
	}
	a, b, d := c.Checks["a"], c.Checks["b"], c.Checks["c"]
	if !slices.Equal(a.Packs, Names{"go", "node"}) || !slices.Equal(b.Packs, Names{"node"}) || !d.DepotOff() || a.DepotOff() || a.Equal(b) || a.Equal(d) || a.Command() == d.Command() {
		t.Fatal(c.Checks)
	}
	for _, setting := range []string{"depot: required", "depot: null", "packs: [../x]", "packs: [go,go]", "packs: []"} {
		if _, err := Parse([]byte("checks: {a: {run: one, " + setting + "}}\nstages: [{name: fast, checks: [a]}]")); err == nil {
			t.Fatal(setting)
		}
	}
}
