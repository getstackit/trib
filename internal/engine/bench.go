package engine

import (
	"context"
	"maps"
	"sync"
	"time"

	"miren.dev/proof/constrain"

	"github.com/getstackit/trib/internal/held"
)

// bench is the room on a worker that takes jobs for several projects. Each project's trib watch
// only knows of its own jobs there, so the worker tells it how many it runs for others.
type bench struct {
	take map[string]int
	most int
	// mostOf is how many jobs of a project may run at once, for those that have a limit of their own.
	mostOf map[string]int

	mu   sync.Mutex
	jobs map[*workshop]map[string]int // what runs now, by lane
	news map[*workshop]chan struct{}  // closed when something changes for the others
	room chan struct{}                // closed when a job ends
}

func _() {
	var b bench
	constrain.GuardedBy(&b.jobs, &b.mu)
	constrain.GuardedBy(&b.news, &b.mu)
	constrain.GuardedBy(&b.room, &b.mu)
}

func newBench(take map[string]int, most int) *bench {
	return &bench{take: take, most: most, jobs: map[*workshop]map[string]int{}, news: map[*workshop]chan struct{}{}, room: make(chan struct{})}
}

// offer returns what a project's trib watch may hand out here now, and a channel that closes when
// that changes. A worker with a single project has no bench, and always offers the same.
func (b *bench) offer(w *workshop) (Offer, <-chan struct{}) {
	now := w.offer
	if b == nil {
		return now, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.news[w] == nil {
		b.news[w] = make(chan struct{})
	}
	now.Elsewhere = b.others(w)
	if limit := b.mostOf[w.project]; limit > 0 {
		// The other side counts both together against Most.
		now.Most = min(now.Most, total(now.Elsewhere)+limit)
	}
	return now, b.news[w]
}

// free says whether a project can start a job here now.
func (b *bench) free(w *workshop, lane string) bool {
	held.Must(&b.mu)
	others, own := b.others(w), b.jobs[w]
	if limit := b.mostOf[w.project]; limit > 0 && total(own) >= limit {
		return false
	}
	return total(others)+total(own) < b.most && others[lane]+own[lane] < b.take[lane]
}

func (b *bench) others(w *workshop) map[string]int {
	constrain.Holds(func() *sync.Mutex { return &b.mu })
	held.Must(&b.mu)
	var sum map[string]int
	for o, lanes := range b.jobs {
		for lane, n := range lanes {
			if o != w && n > 0 {
				if sum == nil {
					sum = map[string]int{}
				}
				sum[lane] += n
			}
		}
	}
	return sum
}

// begin takes a place for a job. Two projects can hand out a job in the same moment, and then
// there is only room for one of them. It waits for a place, because a job that was just stopped
// may still have it, and gives up after a while or when ctx is cancelled. A wait of 0 has no end.
func (b *bench) begin(ctx context.Context, w *workshop, lane string, wait time.Duration) bool {
	if b == nil {
		return true
	}
	var late <-chan time.Time
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		late = timer.C
	}
	for {
		b.mu.Lock()
		if b.free(w, lane) {
			if b.jobs[w] == nil {
				b.jobs[w] = map[string]int{}
			}
			b.jobs[w][lane]++
			b.tell(w)
			b.mu.Unlock()
			return true
		}
		room := b.room
		b.mu.Unlock()
		select {
		case <-room:
		case <-late:
			return false
		case <-ctx.Done():
			return false
		}
	}
}

// end gives the place of a job back.
func (b *bench) end(w *workshop, lane string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.jobs[w][lane]--
	close(b.room)
	b.room = make(chan struct{})
	b.tell(w)
}

// tell lets the other projects know that something changed for them.
func (b *bench) tell(w *workshop) {
	constrain.Holds(func() *sync.Mutex { return &b.mu })
	held.Must(&b.mu)
	maps.DeleteFunc(b.news, func(o *workshop, news chan struct{}) bool {
		if o == w {
			return false
		}
		close(news)
		return true
	})
}

func total(lanes map[string]int) (n int) {
	for _, jobs := range lanes {
		n += jobs
	}
	return n
}
