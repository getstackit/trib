package cli

import (
	"runtime/debug"
	"testing"
)

func TestVersionNamesTheRelease(t *testing.T) {
	built := func(version string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: version}}
	}
	for _, c := range []struct {
		info         *debug.BuildInfo
		commit, want string
	}{
		{built("v0.3.0"), "4b40ab3c", "v0.3.0"},
		{built("(devel)"), "4b40ab3c", "4b40ab3c"},
		{built(""), "4b40ab3c", "4b40ab3c"},
		{nil, "", "unknown, as it was built outside a git repository"},
	} {
		if got := versionOf(c.info, c.commit); got != c.want {
			t.Errorf("%+v at %q: got %q, want %q", c.info, c.commit, got, c.want)
		}
	}
}
