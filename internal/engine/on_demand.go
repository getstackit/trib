package engine

import (
	"os/exec"
	"slices"
	"strings"
	"time"
)

// OnDemandWorker is a destination for single-use workers. Its jobs don't
// occupy places on connected machines or count towards their scaling.
type OnDemandWorker struct {
	Name      string     `json:"name"`
	Installed bool       `json:"installed"`
	Jobs      []PoolJob  `json:"jobs,omitempty"`
	Done      []PoolDone `json:"done,omitempty"`
}

type destination struct {
	configured bool
	installed  bool
	runs       []*PoolJob
	done       []PoolDone
}

func (p *Pool) destinations(c *Config) {
	wanted := map[string]bool{}
	add := func(name string) {
		if name != "" {
			if _, known := wanted[name]; !known {
				_, err := exec.LookPath("trib-exec-" + name)
				wanted[name] = err == nil
			}
		}
	}
	for _, check := range c.Checks {
		add(check.RunsOn)
	}
	for _, step := range c.Steps {
		add(step.RunsOn)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for name, d := range p.demand {
		_, d.configured = wanted[name]
		if !d.configured && len(d.runs) == 0 {
			delete(p.demand, name)
			p.tell()
		}
	}
	for name, installed := range wanted {
		d := p.destination(name)
		if !d.configured || d.installed != installed {
			d.configured, d.installed = true, installed
			p.tell()
		}
	}
}

// Called with p.mu held.
func (p *Pool) destination(name string) *destination {
	if p.demand == nil {
		p.demand = make(map[string]*destination)
	}
	if p.demand[name] == nil {
		p.demand[name] = new(destination)
	}
	return p.demand[name]
}

func (p *Pool) dispatch(j Job) func(bool, error) {
	now := time.Now()
	job := (&task{job: j}).status(now)
	if step, ok := j.step(); ok && step.Stage != "" {
		job.Kind = StageName(step.Stage)
	}
	_, err := exec.LookPath("trib-exec-" + j.RunsOn)
	p.mu.Lock()
	d := p.destination(j.RunsOn)
	d.installed = err == nil
	d.runs = append(d.runs, &job)
	p.tell()
	p.mu.Unlock()
	return func(passed bool, err error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		d.runs = slices.DeleteFunc(d.runs, func(run *PoolJob) bool { return run == &job })
		done := PoolDone{PoolJob: job, State: CheckStateFailed, Seconds: time.Since(now).Seconds(), Unanswered: err != nil}
		if passed && err == nil {
			done.State = CheckStatePassed
		}
		d.done = slices.Insert(d.done, 0, done)
		d.done = d.done[:min(len(d.done), mostDone)]
		p.tell()
	}
}

func (p *Pool) onDemandStatus() (out []OnDemandWorker) {
	for name, d := range p.demand {
		w := OnDemandWorker{Name: name, Installed: d.installed, Done: slices.Clone(d.done)}
		for _, job := range d.runs {
			w.Jobs = append(w.Jobs, *job)
		}
		out = append(out, w)
	}
	slices.SortFunc(out, func(a, b OnDemandWorker) int { return strings.Compare(a.Name, b.Name) })
	return out
}
