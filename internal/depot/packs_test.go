package depot

import (
	"fmt"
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

func TestIncrementalPackSnapshots(t *testing.T) {
	for _, parts := range []bool{false, true} {
		t.Run(fmt.Sprint(parts), func(t *testing.T) { testIncrementalPackSnapshots(t, parts) })
	}
}
func testIncrementalPackSnapshots(t *testing.T, parts bool) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv(BlobToken, "")
	dir := t.TempDir()
	address := "file://" + t.TempDir()
	program := filepath.Join(dir, "trib-pack-example")
	report, err := os.CreateTemp(dir, "report")
	if err != nil {
		t.Fatal(err)
	}
	defer report.Close()
	for _, k := range []string{Token, Address, Password, Report, PackToken, PreviousToken} {
		t.Setenv(k, "")
	}
	grant := func(scope string) string {
		if scope == "" {
			return ""
		}
		_, token := Access(address, "", "check/"+scope)
		return token
	}
	for _, run := range []struct {
		commit, base, version, want string
		exit                        int
	}{
		{"a", "", "v1", "", 0},
		{"b", "a", "v1", "a", 0},
		{"c", "b", "v1", "ab", 1},
		{"d", "c", "v1", "", 0}, // c produced no snapshot
		{"e", "b", "v2", "", 0},
		{"b", "d", "v1", "ab", 0}, // exact wins, b was not mutated by c
		{"f", "a", "v1", "a", 0},
	} {
		t.Chdir(t.TempDir())
		script := `#!/bin/sh
test -z "$TRIB_DEPOT_TOKEN$TRIB_DEPOT_PACK_TOKEN$TRIB_DEPOT_PREVIOUS_TOKEN$TRIB_DEPOT_BLOB_TOKEN" || exit 1
echo '{"caches":[{"env":"DEMO_CACHE","path":"entries","key":"` + run.version + `","incremental":true}]}'
`
		if err := os.WriteFile(program, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(Address, address)
		t.Setenv(Report, report.Name())
		t.Setenv(Token, grant("explicit"+run.commit))
		t.Setenv(PackToken, grant(run.commit))
		if parts {
			t.Setenv(BlobToken, grant("parts"))
		}
		t.Setenv(PreviousToken, grant(run.base))
		t.Setenv("COMMIT", run.commit)
		t.Setenv("WANT", run.want)
		t.Setenv("RC", fmt.Sprint(run.exit))
		got := RunCheck(t.Context(), `set -e
test -z "$TRIB_DEPOT_TOKEN$TRIB_DEPOT_PACK_TOKEN$TRIB_DEPOT_PREVIOUS_TOKEN$TRIB_DEPOT_BLOB_TOKEN" || exit 10
test -n "$DEMO_CACHE" || exit 11
mkdir -p "$DEMO_CACHE/entries"
test "$(cat "$DEMO_CACHE/entries/history" 2>/dev/null || true)" = "$WANT" || exit 12
printf %s "$COMMIT" >> "$DEMO_CACHE/entries/history"
exit "$RC"`, []string{program})
		if got != run.exit {
			t.Fatalf("%+v got exit %d", run, got)
		}
	}
	got := Read(report)
	if len(got) != 7 || !got[1].Previous || !got[1].Incremental || got[1].Result != "hit" || got[5].Previous || got[5].Result != "hit" {
		t.Fatalf("%+v", got)
	}
}

func TestIncrementalCheckout(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir(".git", 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", t.TempDir())
	address := "file://" + t.TempDir()
	report, err := os.CreateTemp(t.TempDir(), "report")
	if err != nil {
		t.Fatal(err)
	}
	defer report.Close()
	for _, k := range []string{Token, PackToken, PreviousToken, Address, Password, Report} {
		t.Setenv(k, "")
	}
	prog := filepath.Join(t.TempDir(), "trib-pack-example")
	for i, run := range []struct {
		version, want string
		exit          int
	}{
		{"v1", "", 0},
		{"v1", "0", 0},
		{"v1", "1", 14},
		{"v1", "", 0}, // Discard even a partially updated directory after failure.
		{"v2", "", 0}, // Changed toolchain.
		{"v2", "4", 0},
	} {
		script := `#!/bin/sh
echo '{"caches":[{"env":"LOCAL_CACHE","path":"artifacts","key":"` + run.version + `","incremental":true}]}'
`
		if err := os.WriteFile(prog, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		_, grant := Access(address, "", fmt.Sprint(i))
		t.Setenv(PackToken, grant)
		t.Setenv(Token, grant)
		t.Setenv(Address, address)
		t.Setenv(Report, report.Name())
		t.Setenv("WANT", run.want)
		t.Setenv("INDEX", fmt.Sprint(i))
		t.Setenv("EXIT", fmt.Sprint(run.exit))
		got := RunCheck(t.Context(), `set -eu
test "$LOCAL_CACHE" = "$TMPDIR/trib-pack/LOCAL_CACHE" || exit 10
test ! -e "$LOCAL_CACHE/private" || exit 11
mkdir -p "$LOCAL_CACHE/artifacts"
touch "$LOCAL_CACHE/private"
test "$(cat "$LOCAL_CACHE/artifacts/value" 2>/dev/null || true)" = "$WANT" || exit 12
echo "$INDEX" > "$LOCAL_CACHE/artifacts/value"
exit "$EXIT"`, []string{prog})
		if got != run.exit {
			t.Fatalf("run %d got exit %d", i, got)
		}
	}
	got := Read(report)
	if len(got) != 6 {
		t.Fatal(got)
	}
	for i, a := range got {
		local := i == 1 || i == 2 || i == 5
		if a.Local != local || local && (a.Result != "hit" || a.Bytes != 0 || a.Upload != 0) {
			t.Errorf("run %d: %+v", i, a)
		}
	}
}

func TestIncrementalCheckoutRejectsLinks(t *testing.T) {
	t.Chdir(t.TempDir())
	external := t.TempDir()
	if err := os.Mkdir(filepath.Join(external, "key"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(".git", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, ".git/trib-pack-TEST_CACHE"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "TEST_CACHE")
	saved := takeCache(dir, "TEST_CACHE", target, "key")
	if saved.warm {
		t.Fatal("followed a linked slot")
	}
	if err := os.Symlink(external, target); err != nil {
		t.Fatal(err)
	}
	saved.keep()
	if _, err := os.Lstat(saved.slot); !os.IsNotExist(err) {
		t.Fatalf("kept a symlink: %v", err)
	}
	if _, err := os.Stat(filepath.Join(external, "key")); err != nil {
		t.Fatal(err)
	}
}
