package depot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackExecution(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	f, err := os.CreateTemp(dir, "report")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	for _, key := range []string{Report, Token, Password, Address} {
		t.Setenv(key, "")
	}
	adapter := filepath.Join(dir, "trib-pack-example")
	script := `#!/bin/sh
test -z "$TRIB_DEPOT_TOKEN$TRIB_DEPOT_PASSWORD" || exit 1
echo '{"caches":[{"key":"v1","env":"EXAMPLE_CACHE","path":"."}]}'
`
	if err := os.WriteFile(adapter, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	address, token := Access("file://"+t.TempDir(), "", "project")
	run := func(command string, want int) {
		t.Helper()
		t.Setenv(Address, address)
		t.Setenv(Token, token)
		t.Setenv(Report, f.Name())
		t.Setenv(Password, "hidden")
		if got := RunCheck(t.Context(), command, Programs([]string{"missing", "example"})); got != want {
			t.Fatalf("exit %d, want %d", got, want)
		}
	}
	const cmd = `set -e
test -z "$TRIB_DEPOT_TOKEN$TRIB_DEPOT_PASSWORD"
test -n "$EXAMPLE_CACHE"
if ! test -e "$EXAMPLE_CACHE/output"; then
 mkdir -p "$EXAMPLE_CACHE"
 echo once >> builds
 echo yes > "$EXAMPLE_CACHE/output"
fi
echo ran >> checks`
	run(cmd, 0)
	run(cmd, 0)
	run("exit 75", 75)
	for name, want := range map[string]string{"checks": "ran\nran\n", "builds": "once\n"} {
		b, err := os.ReadFile(name)
		if err != nil || string(b) != want {
			t.Fatalf("%q %v", b, err)
		}
	}
	got := Read(f)
	if len(got) != 3 || got[0].Result != "miss" || got[1].Result != "hit" || got[1].Build != 0 || got[1].Pack != "example" {
		t.Fatalf("%+v", got)
	}
	t.Setenv("EXAMPLE_CACHE", "mine")
	run(`test "$EXAMPLE_CACHE" = mine`, 0)
	if err := os.WriteFile(adapter, []byte(strings.Replace(script, "EXAMPLE_CACHE", "PATH", 1)), 0700); err != nil {
		t.Fatal(err)
	}
	run("exit 19", 19)
}
