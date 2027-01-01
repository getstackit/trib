package engine

import (
	"context"
	"maps"
	"slices"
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
	// alone has the projects that never run beside another one.
	alone map[string]bool

	mu   sync.Mutex
	jobs map[*workshop]map[string]int // what runs now, by lane
	news map[*workshop]chan struct{}  // closed when something changes for the others
	room chan struct{}                // closed when there may be more room
	line []*inLine                    // jobs of projects that run alone, waiting for the others here to end
}

type inLine struct {
	*workshop
	lane string
}

func _() {
	var b bench
	constrain.GuardedBy(&b.jobs, &b.mu)
	constrain.GuardedBy(&b.news, &b.mu)
	constrain.GuardedBy(&b.room, &b.mu)
	constrain.GuardedBy(&b.line, &b.mu)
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
	for _, o := range b.line {
		if o.workshop != w {
			if now.Elsewhere == nil {
				now.Elsewhere = map[string]int{}
			}
			now.Elsewhere[o.lane]++ // it comes next, so there is no room even before it begins
		}
	}
	switch {
	case b.closedTo(w):
		now.Most = total(now.Elsewhere)
	case b.alone[w.project]:
		// It may have a job although others run, as those then make way: nothing of theirs starts any more.
		// Most and Take stay as they are, because the other side reads from them how large a worker is.
		now.Elsewhere = nil
	}
	if limit := b.mostOf[w.project]; limit > 0 {
		// The other side counts both together against Most.
		now.Most = min(now.Most, total(now.Elsewhere)+limit)
	}
	return now, b.news[w]
}

// closedTo says whether another project has this machine for itself, or is about to.
func (b *bench) closedTo(w *workshop) bool {
	constrain.Holds(func() *sync.Mutex { return &b.mu })
	held.Must(&b.mu)
	for o, lanes := range b.jobs {
		if o != w && b.alone[o.project] && total(lanes) > 0 {
			return true
		}
	}
	return len(b.line) > 0 && b.line[0].workshop != w
}

// free says whether a project can start a job here now.
func (b *bench) free(w *workshop, lane string) bool {
	constrain.Holds(func() *sync.Mutex { return &b.mu })
	held.Must(&b.mu)
	others, own := b.others(w), b.jobs[w]
	if b.closedTo(w) || b.alone[w.project] && total(others) > 0 {
		return false
	}
	busy := total(own)
	if limit := b.mostOf[w.project]; limit > 0 && busy >= limit {
		return false
	}
	offer := Offer{Take: b.take, Most: b.most, Elsewhere: others}
	return offer.totalRoom(busy) > 0 && offer.laneRoom(lane, own[lane]) > 0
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
// Nor has that of a project that runs alone, since what it waits for can take as long as a check.
func (b *bench) begin(ctx context.Context, w *workshop, lane string, wait time.Duration) bool {
	if b == nil {
		return true
	}
	if b.alone[w.project] {
		defer b.queue(w, lane)()
		wait = 0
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
	b.moreRoom(w)
}

// queue keeps the other projects from starting anything here, until the job leaves the line.
func (b *bench) queue(w *workshop, lane string) (leave func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	place := &inLine{w, lane}
	b.line = append(b.line, place)
	b.tell(w)
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.line = slices.DeleteFunc(b.line, func(o *inLine) bool { return o == place })
		b.moreRoom(w)
	}
}

func (b *bench) moreRoom(w *workshop) {
	constrain.Holds(func() *sync.Mutex { return &b.mu })
	held.Must(&b.mu)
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
