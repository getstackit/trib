package engine

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestPoolStatusHasWhatAWorkerFinished(t *testing.T) {
	p := newPool(Repo{}, testPassword, io.Discard)
	w := p.register(Offer{Name: "one", VisibleCPUs: 2, Most: 1, Take: map[string]int{Other: 1}}, make(chan attemptID, 1))
	for i := range mostDone + 1 {
		w.finished(&task{job: Job{Check: "test", Kind: "fast"}, given: time.Now().Add(-time.Minute)}, Result{outcome: outcomeOf(i != mostDone), Memory: 123 * megabyte})
	}
	status := p.status()
	if !strings.Contains(status.String(), "at most 1 at once, 2 visible CPUs") || strings.Count(status.String(), "test 123 MB") != 1 {
		t.Fatal(status.String())
	}
	done := status.Workers[0].Done
	if len(done) != mostDone || done[0].State != CheckStateFailed || done[1].State != CheckStatePassed || done[0].Seconds < 60 {
		t.Fatalf("got %+v", done)
	}
}
