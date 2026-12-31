package engine

import "testing"

func TestLandingPolicies(t *testing.T) {
	for _, tc := range []struct {
		name                                     string
		q                                        Request
		stage                                    string
		ordinary, risk, exact, publishWithReport bool
	}{
		{"submitted", Request{}, "", true, true, false, false},
		{"forge", Request{autoPull: 1}, "", true, true, true, false},
		{"to stage", Request{}, "production", true, false, true, false},
		{"from stage", Request{mends: []string{"fix"}}, "", false, false, false, false},
		{"revert", Request{reverts: "tip"}, "", false, false, false, true},
		{"restore", Request{restores: []string{"tip"}}, "", false, false, false, true},
	} {
		l := lander{hotfix: tc.stage}
		if tc.q.ordinary() != tc.ordinary || l.usesRisk(tc.q) != tc.risk || l.needsExactTip(tc.q) != tc.exact || landsOnly([]Request{tc.q}) == tc.publishWithReport {
			t.Errorf("unexpected policy for %s", tc.name)
		}
	}
}
