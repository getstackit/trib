package adapter

import "testing"

func TestGraphNodes(t *testing.T) {
	for _, nodes := range []string{
		`[{"path":"out"}]`,
		`[{"path":"../out","depends_on":[]}]`,
		`[{"path":"out","depends_on":["/outside"]}]`,
		`[{"path":"out","depends_on":[]},{"path":"out","depends_on":[]}]`,
	} {
		if err := Read([]byte(`{"checks":[],"nodes":`+nodes+`}`), &GraphAnswer{}); err == nil {
			t.Errorf("accepted %s", nodes)
		}
	}
}
