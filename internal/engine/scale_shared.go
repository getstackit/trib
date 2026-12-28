package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// LoadPath is where a trib watch says what it has for workers to do, and hears how many there
// are going to be.
const LoadPath = "/work/load"

// sentLoad is a load on its way to whoever decides for several projects.
type sentLoad struct {
	Workers  int  `json:"workers"`
	Each     int  `json:"each"`
	Busy     int  `json:"busy"`
	Draining bool `json:"draining,omitempty"`
	Long     bool `json:"long,omitempty"`
	Pending  bool `json:"pending,omitempty"`
	Waiting  int  `json:"waiting,omitempty"`
	Aside    bool `json:"aside,omitempty"`
	Asks     bool `json:"asks,omitempty"`
}

func (l load) wire() sentLoad {
	return sentLoad{l.workers, l.each, l.busy, l.draining, l.long, l.pending, l.waiting, l.aside, l.asks}
}

func (l sentLoad) load() load {
	return load{l.Workers, l.Each, l.Busy, l.Draining, l.Long, l.Pending, l.Waiting, l.Aside, l.Asks}
}

// and adds up what two projects have for the same workers. Both see the same ones, and which of
// those are busy, but a worker may have reached only one of them so far.
func (l load) and(o load) load {
	return load{workers: max(l.workers, o.workers), each: max(l.each, o.each), busy: max(l.busy, o.busy),
		draining: l.draining || o.draining, long: l.long || o.long, pending: l.pending || o.pending, waiting: l.waiting + o.waiting,
		aside: l.aside || o.aside, asks: l.asks || o.asks}
}

// planned is what somebody else decided about a pool's workers.
type planned struct {
	Want *int `json:"want,omitempty"` // nil before it's known
	Most int  `json:"most"`
}

func (p *Pool) tellLoad(w http.ResponseWriter, r *http.Request) {
	var plan planned
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&plan); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	p.wanted, p.most = plan.Want, plan.Most
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p.load().wire())
}

// ScaleShared has an adapter start and stop the workers that several projects share, until ctx is
// cancelled. watches returns where each project's trib watch hears workers, and the password
// for that, or an empty address if it doesn't run now.
func ScaleShared(ctx context.Context, out io.Writer, name string, scale Scale, password string, watches func() map[string]string) error {
	if err := checkScaler(name); err != nil {
		return err
	}
	plan := planned{Most: scale.Max}
	keepWorkers(ctx, scale, out, func() load { return sharedLoad(ctx, plan, watches()) }, func(want int) { plan.Want = &want }, askForWorkers(ctx, Repo{Dir: "."}, name, password))
	return nil
}

// sharedLoad asks each trib watch. One that doesn't answer may have work, so that no worker
// goes because of it.
func sharedLoad(ctx context.Context, plan planned, watches map[string]string) (sum load) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var mu sync.Mutex
	var wg sync.WaitGroup
	for at, password := range watches {
		wg.Go(func() {
			l, err := askLoad(ctx, plan, at, password)
			if err != nil {
				l = load{pending: true}
			}
			mu.Lock()
			defer mu.Unlock()
			sum = sum.and(l)
		})
	}
	wg.Wait()
	return sum
}

func askLoad(ctx context.Context, plan planned, at, password string) (load, error) {
	body, err := json.Marshal(plan)
	if err != nil {
		return load{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at+LoadPath, bytes.NewReader(body))
	if err != nil {
		return load{}, err
	}
	req.SetBasicAuth("trib-host", password)
	res, err := workClient.Do(req)
	if err != nil {
		return load{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return load{}, fmt.Errorf("asking for what there is to do: %s", res.Status)
	}
	var l sentLoad
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&l)
	return l.load(), err
}
