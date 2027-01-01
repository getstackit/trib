package protocol

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLandingTrailer(t *testing.T) {
	pulls := 0
	for _, branch := range []string{"queue=fast", "merge=1s"} {
		landing := Landing{
			Branch: branch, Request: "tip", Waited: 5 * time.Second, Timed: true, Together: 2,
			Phases: &LandingPhases{
				Approval: time.Second, Queue: 2 * time.Second, Verification: time.Second,
				Merge: time.Second, Retries: time.Second,
			},
			Run: "run", ID: "landing", Pulls: &pulls, Proof: &LandingProof{Build: "watcher", Checked: 0},
		}
		want := "Trib-Landed: " + branch + " request=tip waited=5s together=2 approval=1s queue=2s verification=1s merge=1s retries=1s run=run landing=landing pulls=0 trib=watcher checked=0"
		if got := landing.Trailer(); got != want {
			t.Errorf("encoded %q, want %q", got, want)
		}
		if got := ParseLanding(strings.TrimPrefix(want, "Trib-Landed: ")); !reflect.DeepEqual(got, landing) {
			t.Errorf("decoded %+v, want %+v", got, landing)
		}
	}
}

func TestParseLandingLegacy(t *testing.T) {
	const value = "request=branch request=tip waited=2s future=value"
	older := ParseLanding(value)
	if older.Branch != "request=branch" || older.Request != "tip" || !older.Timed || older.Waited != 2*time.Second ||
		older.Together != 1 || older.Phases != nil || older.Pulls != nil || older.Proof != nil {
		t.Errorf("decoded older landing %+v", older)
	}
	phased := ParseLanding(value + " approval=0s queue=1s verification=1s merge=0s")
	if want := (LandingPhases{Queue: time.Second, Verification: time.Second}); phased.Phases == nil || *phased.Phases != want {
		t.Errorf("decoded older phases %+v, want %+v", phased.Phases, want)
	}
	if invalid := ParseLanding("work request=tip waited=-1s"); invalid.Timed || invalid.Request != "tip" {
		t.Errorf("decoded invalid wait %+v", invalid)
	}
}

func TestParseLandingInvalidPhases(t *testing.T) {
	for _, bad := range []string{
		"",
		"approval=1s queue=0s verification=0s",
		"approval=1s queue=-1s verification=0s merge=1s",
		"approval=1s queue=0s verification=0s merge=0s merge=0s",
		"approval=1s queue=2s verification=0s merge=0s",
		"approval=0s queue=1s verification=0s merge=0s retries=-1s",
		"approval=0s queue=1s verification=0s merge=0s retries=2s",
		"approval=0s queue=1s verification=0s merge=0s retries=0s retries=0s",
		"approval=2562047h queue=1h verification=0s merge=0s",
	} {
		got := ParseLanding("work request=tip waited=1s " + bad)
		if got.Phases != nil || !got.Timed || got.Waited != time.Second {
			t.Errorf("%q decoded as %+v", bad, got)
		}
	}
}

func TestLandingChecks(t *testing.T) {
	for _, tt := range []struct {
		value, build string
		count        int
	}{
		{"work trib=a checked=0", "a", 0},
		{"trib=branch checked=3 run=x trib=b", "b", 3},
		{"checked=5 trib=b checked=0", "b", 0},
		{"work checked=2", "", 0},
		{"work trib=a", "", 0},
		{"work trib=a checked=no", "", 0},
		{"work trib=a checked=-1", "", 0},
		{"work trib=a checked=1 checked=0", "", 0},
		{"work trib=a trib=b checked=1", "", 0},
	} {
		got := ParseLanding(tt.value).Proof
		var want *LandingProof
		if tt.build != "" {
			want = &LandingProof{Build: tt.build, Checked: tt.count}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q gave %+v, want %+v", tt.value, got, want)
		}
	}
}
