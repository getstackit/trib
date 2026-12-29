package config

import "testing"

func TestCheckSecretNames(t *testing.T) {
	read := func(fields string) (*Config, error) {
		return Parse([]byte("checks: {fetch: {run: get, " + fields + "}}\nstages: [{name: fast, checks: [fetch]}]"))
	}
	for _, fields := range []string{"secrets: [A, A]", "secrets: [A=value]", "secrets: [A], tests: report.xml", "secrets: [A], runs_on: elsewhere"} {
		if _, err := read(fields); err == nil {
			t.Errorf("accepted %s", fields)
		}
	}
	c, err := read("secrets: [TOKEN]")
	if err != nil {
		t.Fatal(err)
	}
	with := c.Checks["fetch"]
	plain := with
	plain.Secrets = nil
	if with.Equal(plain) || with.Command() == plain.Command() {
		t.Error("secret names must participate in evidence")
	}
}
