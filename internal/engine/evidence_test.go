package engine

import (
	"reflect"
	"testing"
	"time"
)

func TestCompactEvidence(t *testing.T) {
	const key = "7bd2433c05623deae98a919d9a4a217b"
	const prefix = "Trib-Evidence: test "
	const line = prefix + key + " 40.91s linux/amd64"
	if got := afterMemory(trailer("test", key, 40910*time.Millisecond, "linux/amd64"), 125*megabyte); got != line+" 125MB" {
		t.Fatalf("wrote %q", got)
	}
	message := line + " 125MB failed=2 muted=a:b,:c via=request new=value\n\nbody\n" +
		prefix + "passed key=" + key + " run=3s on=darwin/arm64 memory=32MB\n" +
		line + " muted=x:y\n" + prefix + key + " 0s -"
	want := []evidence{
		{check: "test", key: key, run: 40910 * time.Millisecond, on: "linux/amd64", memory: 125 * megabyte, failed: 2, muted: []string{"a:b", ":c"}, request: true},
		{check: "test", key: key, run: 3 * time.Second, on: "darwin/arm64", memory: 32 * megabyte},
		{check: "test", key: key, run: 40910 * time.Millisecond, on: "linux/amd64", muted: []string{"x:y"}},
		{check: "test", key: key},
	}
	if got := parseTrailers(message); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for _, bad := range []string{
		"failed key=" + key + " run=1s", "bad 1s linux/amd64", key + " 1s",
		key + " -1s linux/amd64", key + " nope linux/amd64", key + " 1s muted=a/b",
		key + " 1s linux/amd64 on=darwin/arm64", key + " 1s linux/amd64 5MB muted=",
		key + " 1s linux/amd64 2GB", key + " 1s linux/amd64 key=" + key,
	} {
		if got := parseTrailers(prefix + bad); len(got) != 0 {
			t.Errorf("accepted %q", bad)
		}
	}
}

func hasEvidenceFor(message, check string) bool {
	for _, e := range parseTrailers(message) {
		if e.check == check {
			return true
		}
	}
	return false
}
