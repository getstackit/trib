package protocol

import (
	"strings"
	"testing"
)

func TestLandingChecks(t *testing.T) {
	for _, tt := range []struct {
		value, build string
		count        int
	}{
		{"work trib=a checked=0", "a", 0},
		{"trib=branch checked=3 run=x trib=b", "b", 3},
		{"work checked=2", "", 0},
		{"work trib=a", "", 0},
		{"work trib=a checked=no", "", 0},
		{"work trib=a checked=-1", "", 0},
		{"work trib=a checked=1 checked=0", "", 0},
		{"work trib=a trib=b checked=1", "", 0},
	} {
		if build, count := LandingChecks(strings.Fields(tt.value)); build != tt.build || count != tt.count {
			t.Errorf("%q gave %q, %d, want %q, %d", tt.value, build, count, tt.build, tt.count)
		}
	}
}
