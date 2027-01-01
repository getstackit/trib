package engine

import (
	"runtime"
	"slices"
)

// Platform is a kind of machine: its operating system and processor, such as linux/amd64.
type Platform string

// thisPlatform is the one that trib runs on, and so do its checks unless workers do them.
const thisPlatform = Platform(runtime.GOOS + "/" + runtime.GOARCH)

// pass is a commit that records one, and where the check ran.
type pass struct {
	commit string
	on     Platform // empty if the evidence doesn't say
	muted  []string // the tests that failed, but were muted
}

// passes has those that evidence tells of by its key, newest first. There is one for each
// platform, unless some only count as long as a test is muted.
type passes map[EvidenceKey][]pass

// add takes in what a commit says, unless a newer one said the same.
func (p passes) add(e evidence, commit string) bool {
	if slices.ContainsFunc(p[e.key], func(old pass) bool {
		return old.on == e.on && (len(old.muted) == 0 || slices.Equal(old.muted, e.muted))
	}) {
		return false
	}
	p[e.key] = append(p[e.key], pass{commit, e.on, e.muted})
	return true
}

// elsewhere says whether a check passed before it did again, but only on other platforms.
func (p passes) elsewhere(again evidence) bool {
	before := p[again.key]
	return again.on != "" && len(before) > 0 &&
		!slices.ContainsFunc(before, func(b pass) bool { return b.on == "" || b.on == again.on })
}

// proof returns the commit whose evidence says that a check passed, or nothing if none counts.
//
// What decides whether work lands, or a commit passes a stage, only believes passes from
// machines like those that would run the check, unless the check says that it can't matter.
// Everybody else takes any pass: trib commit has nothing to add to one, and who only looks
// can't tell what kind of machine decides. Evidence from before trib wrote down where a check
// passed counts like it did then.
func (t *Trib) proof(c plannedCheck, found passes) string {
	sha, _, _ := t.proofReason(c, found)
	return sha
}

func (t *Trib) proofReason(c plannedCheck, found passes) (string, string, Platform) {
	var why string
	var previous Platform
	places := platformsOf(t.backend, c.kind)
	for _, p := range found[c.key] {
		miss := c.passProblem(p.on, places, t.muted(c.name, p.muted))
		if miss == "" {
			return p.commit, "", ""
		}
		if why == "" || miss == otherPlatform {
			why, previous = miss, p.on
		}
	}
	return "", why, previous
}

const otherPlatform = "the earlier pass was on another platform"

// Apply the same rules to a saved pass as to a commit. A replacement
// watcher can have different workers and a different set of active mutes.
func (t *Trib) passProblem(c plannedCheck, on Platform, muted []string) string {
	return c.passProblem(on, platformsOf(t.backend, c.kind), t.muted(c.name, muted))
}

func (c plannedCheck) passProblem(on Platform, places []Platform, mutesValid bool) string {
	if !mutesValid {
		return "the earlier pass depended on an expired mute"
	}
	if !c.Anywhere && on != "" && len(places) != 0 && !slices.Contains(places, on) {
		return otherPlatform
	}
	return ""
}

// platformsOf returns the platforms on which a backend runs a kind of check, if it is there to
// decide something.
func platformsOf(b Backend, kind string) []Platform {
	switch b := b.(type) {
	case yielding:
		return platformsOf(b.Backend, kind)
	case *behind:
		return platformsOf(b.Backend, kind)
	case interface{ platforms(StageName) []Platform }:
		return b.platforms(StageName(kind))
	}
	return nil
}

func (l *Local) platforms(StageName) []Platform {
	if !l.decides {
		return nil
	}
	return []Platform{thisPlatform}
}

// platforms goes by the workers that take a kind of check, and by the last ones if there are
// none now. Until any has said what it is, they are taken to be like this machine.
func (p *Pool) platforms(kind StageName) []Platform {
	p.mu.Lock()
	defer p.mu.Unlock()
	var all []Platform
	for _, w := range p.workers {
		if _, ok := w.lane(kind); ok && !w.releaseOnly() && w.On != "" && !slices.Contains(all, w.On) {
			all = append(all, w.On)
		}
	}
	if len(all) == 0 {
		return []Platform{thisPlatform}
	}
	return all
}

// decide has the checks that run here count as those that let work land or a commit pass a
// stage.
func (t *Trib) decide() {
	if l, ok := t.backend.(*Local); ok {
		l.decides = true
	}
}
