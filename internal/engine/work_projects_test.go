package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// twoProjects has a pool for each of two projects behind one address, as trib host does.
func twoProjects(t *testing.T) (a, one, two *fixture, first, second *Pool, address string, names *atomic.Value) {
	t.Helper()
	return twoProjectsFrom(t, newFixture(t))
}

func twoProjectsFrom(t *testing.T, f *fixture) (a, one, two *fixture, first, second *Pool, address string, names *atomic.Value) {
	t.Helper()
	a, one = shareFixture(t, f)
	_, two = shareFixture(t, newSerialFixture(t))
	names = new(atomic.Value)
	names.Store([]string{"one", "two"})
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+ProjectsPath, func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(names.Load()) })
	first, second = newPool(one.repo, testPassword, one.Trib.out), newPool(two.repo, testPassword, two.Trib.out)
	mux.Handle("/p/one/", http.StripPrefix("/p/one", first))
	mux.Handle("/p/two/", http.StripPrefix("/p/two", second))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return a, one, two, first, second, server.URL, names
}

func TestAWorkerSharesItsRoomBetweenProjects(t *testing.T) {
	a, one, two, first, second, address, _ := twoProjects(t)
	dir := t.TempDir()
	hold := func(f *fixture, name string) Job {
		return f.unpushed("echo > "+dir+"/"+name+"-$TRIB_SLOT; until test -e "+dir+"/go; do sleep 0.02; done", "fast")
	}
	started := func() int { found, _ := filepath.Glob(dir + "/*-*"); return len(found) }
	results := make(chan outcome, 8)
	run := func(p *Pool, job Job) {
		go func() {
			var out bytes.Buffer
			res, err := p.Run(context.Background(), job, &out)
			results <- outcome{res: res, err: err, output: out.Bytes()}
		}()
	}
	for range 4 {
		run(first, hold(one, "one"))
		run(second, hold(two, "two"))
	}
	eventually(t, "they wait", func() bool { return len(first.status().Waiting)+len(second.status().Waiting) == 2 })
	worker(t, a, address, "fast=3", 3)
	eventually(t, "it is full", func() bool { return started() == 3 })
	eventually(t, "each project knows what the other one has there", func() bool {
		for _, p := range []*Pool{first, second} {
			s := p.status()
			if len(s.Workers) != 1 || s.Workers[0].Running["fast"]+s.Workers[0].Elsewhere["fast"] != 3 {
				return false
			}
		}
		return true
	})
	time.Sleep(100 * time.Millisecond)
	if n := started(); n != 3 {
		t.Errorf("runs %d at once, want 3", n)
	}
	os.WriteFile(dir+"/go", nil, 0o644)
	for range 8 {
		if o := <-results; o.err != nil || !o.res.Passed() {
			t.Errorf("%+v, %v\n%s", o.res, o.err, o.output)
		}
	}
}

func TestAProjectLeavesRoomForOthers(t *testing.T) {
	a, one, two, first, second, address, _ := twoProjects(t)
	dir := t.TempDir()
	started := func(name string) int { found, _ := filepath.Glob(dir + "/" + name + "-*"); return len(found) }
	hold := func(f *fixture, name string) Job {
		return f.unpushed("echo > "+dir+"/"+name+"-$TRIB_SLOT; until test -e "+dir+"/go; do sleep 0.02; done", "fast")
	}
	results := make(chan outcome, 8)
	run := func(p *Pool, job Job) {
		go func() {
			res, err := p.Run(context.Background(), job, &bytes.Buffer{})
			results <- outcome{res: res, err: err}
		}()
	}
	for range 3 {
		run(first, hold(one, "one"))
	}
	eventually(t, "they wait", func() bool { return len(first.status().Waiting) == 1 && first.status().Waiting["fast"] == 3 })
	sharingWorker(t, a, address, "fast=3", 3, Sharing{MostOf: map[string]int{"one": 2, "gone": 1}})
	eventually(t, "the first project has as much as it may", func() bool { return started("one") == 2 })
	time.Sleep(100 * time.Millisecond)
	if n := started("one"); n != 2 {
		t.Errorf("runs %d of the first project, want 2", n)
	}
	run(second, hold(two, "two"))
	eventually(t, "the second one still finds room", func() bool { return started("two") == 1 })
	os.WriteFile(dir+"/go", nil, 0o644)
	for range 4 {
		if o := <-results; o.err != nil || !o.res.Passed() {
			t.Errorf("%+v, %v", o.res, o.err)
		}
	}
}

func TestAWorkerFollowsWhichProjectsThereAre(t *testing.T) {
	a, one, two, first, second, address, names := twoProjects(t)
	names.Store([]string{"one"})
	repo := Repo{Dir: t.TempDir()}
	if _, err := repo.run("init", "-q", "."); err != nil {
		t.Fatal(err)
	}
	take := map[string]int{Other: 2}
	local := newLocal(repo, 2)
	local.numbers = &slotNumbers{}
	c := &crew{workshop: &workshop{Trib: newTrib(repo, local, a.Trib.out), client: workClient, callFor: workCall, beat: workBeat, password: testPassword, base: address,
		offer: Offer{Name: "w", Take: take, Most: 2}}, bench: newBench(take, 2), every: 10 * time.Millisecond, at: map[string]context.CancelFunc{}}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); c.run(ctx, ctx) }()
	defer func() { stop(); <-done }()
	pass := func(p *Pool, f *fixture) {
		t.Helper()
		if res, err := p.Run(context.Background(), f.unpushed("true", "fast"), &bytes.Buffer{}); err != nil || !res.Passed() {
			t.Fatalf("%+v, %v", res, err)
		}
	}
	pass(first, one)
	if n := len(second.status().Workers); n != 0 {
		t.Fatalf("%d workers for a project that isn't there", n)
	}
	names.Store([]string{"two"})
	pass(second, two)
	eventually(t, "it leaves the first one", func() bool {
		first.mu.Lock()
		defer first.mu.Unlock()
		for _, w := range first.workers {
			if w.asks != nil {
				return false
			}
		}
		return true
	})
}

// What a check of one project keeps in its home and checkout is out of reach for another project's,
// also while it runs.
func TestAProjectsChecksCantReachAnothers(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	if _, err := exec.LookPath("useradd"); err != nil {
		t.Skip("needs useradd")
	}
	t.Setenv("TMPDIR", "/tmp") // trib commit gives checks one that only their own user can enter, as is t.TempDir
	a, one, two, first, second, address, _ := twoProjectsFrom(t, newSerialFixture(t))
	dir, err := os.MkdirTemp("", "trib-projects-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	os.Chmod(dir, 0o755)
	repo := Repo{Dir: dir + "/repo"}
	forgetAfterTest(t, repo.Dir)
	if err := os.MkdirAll(dir+"/home/.cache", 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(dir+"/home/.cache/warm", []byte("warm"), 0o644)
	if err := os.Mkdir(repo.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.run("init", "-q", "."); err != nil {
		t.Fatal(err)
	}
	local := newLocal(repo, 2)
	local.numbers = &slotNumbers{}
	local.as = &account{name: "t" + strings.ToLower(rand.Text()[:8]), home: dir + "/home", uid: 65534, gid: 65534}
	t.Cleanup(func() {
		for _, name := range []string{"one", "two"} {
			exec.Command("userdel", local.as.accountName(name)).Run()
		}
	})
	take := map[string]int{Other: 2}
	c := &crew{workshop: &workshop{Trib: newTrib(repo, local, a.Trib.out), client: workClient, callFor: workCall, beat: workBeat, password: testPassword, base: address,
		offer: Offer{Name: "w", Take: take, Most: 2}}, bench: newBench(take, 2), every: 10 * time.Millisecond, at: map[string]context.CancelFunc{}}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); c.run(ctx, ctx) }()
	defer func() { stop(); <-done }()

	// The first one says where its files are, and stays until the second has looked.
	shared := dir + "/shared"
	os.Mkdir(shared, 0o755)
	os.Chmod(shared, 0o777)
	held := make(chan outcome, 1)
	go func() {
		var out bytes.Buffer
		check, _ := one.unpushed(`set -e
test "$(cat ~/.cache/warm)" = warm
echo changed >~/.cache/warm
echo source >source
git() { command git -c safe.directory='*' "$@"; } # as in the image
git log -1 >/dev/null
echo "home=$HOME checkout=$PWD pid=$$ repo=$(git rev-parse --path-format=absolute --git-common-dir) user=$(id -un)" >`+shared+`/new
mv `+shared+`/new `+shared+`/one
until test -e `+shared+`/go; do sleep 0.02; done
test "$(cat ~/.cache/warm)" = changed`, "fast").check()
		check.Keep = true // in a checkout that stays, and the other one in a new one
		res, err := first.Run(context.Background(), check.scheduled(), &out)
		held <- outcome{res: res, err: err, output: out.Bytes()}
	}()
	eventually(t, "the first project's check runs", func() bool { _, err := os.Stat(shared + "/one"); return err == nil })
	var out bytes.Buffer
	res, err := second.Run(context.Background(), two.unpushed(`eval "$(cat `+shared+`/one)"
fail() { echo "$*"; bad=1; }
git -c safe.directory='*' log -1 >/dev/null || fail no history
test "$(id -un)" != "$user" || fail same user
test "$(cat "$HOME/.cache/warm")" = warm || fail the cache is not its own
for path in "$home/.cache/warm" "$checkout/source" "$repo/HEAD" "/proc/$pid/environ"; do
	! cat "$path" >/dev/null 2>&1 || fail "can read $path"
done
! touch "$home/.cache/new" 2>/dev/null || fail can write to the cache
! kill -0 "$pid" 2>/dev/null || fail can stop the check
test -z "$bad"`, "fast"), &out)
	os.WriteFile(shared+"/go", nil, 0o644)
	if err != nil || !res.Passed() {
		t.Errorf("%+v, %v\n%s", res, err, out.String())
	}
	if o := <-held; o.err != nil || !o.res.Passed() {
		t.Errorf("%+v, %v\n%s", o.res, o.err, o.output)
	}
	if data, _ := os.ReadFile(dir + "/home/.cache/warm"); string(data) != "warm" {
		t.Errorf("a check changed what the homes are copied from: %q", data)
	}
}

func TestAccountNamesStayShortAndApart(t *testing.T) {
	a := &account{name: "checks"}
	if got := a.accountName("stackit"); got != "checks-stackit" {
		t.Error(got)
	}
	long := strings.Repeat("a", 60)
	x, y := a.accountName(long+"x"), a.accountName(long+"y")
	if x == y || len(x) > longestAccount || len(y) > longestAccount {
		t.Error(x, y)
	}
}

// Two projects can hand out a job before either knows of the other's.
func TestAJobThatFindsNoRoomGoesBack(t *testing.T) {
	a, b := twoMachines(t)
	p, address := pooled(t, b)
	bench := newBench(map[string]int{"fast": 1}, 1)
	other := &workshop{}
	if !bench.begin(t.Context(), other, "fast", time.Second) {
		t.Fatal("there was no room to begin with")
	}
	repo := a.repo
	w := &workshop{Trib: newTrib(repo, newLocal(repo, 1), a.Trib.out), client: workClient, callFor: workCall, beat: 10 * time.Millisecond, password: testPassword,
		base: address, offer: Offer{Name: "w", Take: map[string]int{"fast": 1}, Most: 1}, bench: bench}
	ended := make(chan outcome, 1)
	go func() {
		res, err := p.Run(context.Background(), b.unpushed("true", "fast"), &bytes.Buffer{})
		ended <- outcome{res: res, err: err}
	}()
	sent, err := w.next(t.Context(), w.offer) // which says nothing of the other project
	if err != nil || sent == nil {
		t.Fatal(sent, err)
	}
	w.do(t.Context(), t.Context(), sent)
	if said := b.said(); !strings.Contains(said, "  back  ") {
		t.Errorf("doesn't say that it came back:\n%s", said)
	}
	bench.end(other, "fast")
	if sent, err = w.next(t.Context(), w.offer); err != nil || sent == nil {
		t.Fatal(sent, err)
	}
	w.do(t.Context(), t.Context(), sent)
	if o := <-ended; o.err != nil || !o.res.Passed() {
		t.Errorf("%+v, %v", o.res, o.err)
	}
}

func TestAProjectThatRunsAlone(t *testing.T) {
	a, one, two, first, second, address, _ := twoProjects(t)
	dir := t.TempDir()
	started := func(name string) int { found, _ := filepath.Glob(dir + "/" + name + "-*"); return len(found) }
	hold := func(f *fixture, name string) Job {
		return f.unpushed("echo > "+dir+"/"+name+"-$TRIB_SLOT; until test -e "+dir+"/end-"+name+"; do sleep 0.02; done", "fast")
	}
	end := func(name string) { os.WriteFile(dir+"/end-"+name, nil, 0o644) }
	results := make(chan outcome, 8)
	run := func(p *Pool, job Job) {
		go func() {
			res, err := p.Run(context.Background(), job, &bytes.Buffer{})
			results <- outcome{res: res, err: err}
		}()
	}
	sharingWorker(t, a, address, "fast=3", 3, Sharing{Alone: []string{"two"}})
	run(first, hold(one, "one"))
	eventually(t, "the first project's check runs", func() bool { return started("one") == 1 })
	run(second, hold(two, "two"))
	run(second, hold(two, "two"))
	eventually(t, "the worker has the check that runs alone", func() bool {
		s := second.status()
		return len(s.Workers) == 1 && s.Workers[0].Running["fast"] == 2
	})
	if w := second.status().Workers[0]; w.Most != 3 || w.Take["fast"] != 3 {
		t.Errorf("the worker says %s, want its real size, by which trib starts more of them", w.Offer)
	}
	eventually(t, "it takes nothing else of the first project", func() bool {
		s := first.status()
		return len(s.Workers) == 1 && s.Workers[0].Elsewhere["fast"] == 2 && s.Workers[0].Most == 2
	})
	run(first, hold(one, "one"))
	time.Sleep(100 * time.Millisecond)
	if one, two := started("one"), started("two"); one != 1 || two != 0 {
		t.Errorf("runs %d of the first project and %d of the one that runs alone, want 1 and 0", one, two)
	}
	end("one")
	eventually(t, "both checks of the second project run", func() bool { return started("two") == 2 })
	if n := first.status().Waiting["fast"]; n != 1 {
		t.Errorf("%d of the first project wait, want 1", n)
	}
	end("two")
	for range 4 {
		if o := <-results; o.err != nil || !o.res.Passed() {
			t.Errorf("%+v, %v", o.res, o.err)
		}
	}
}

// Projects of both kinds start and stop jobs in any order, and none ends up waiting for ever.
func TestNothingRunsBesideAProjectThatRunsAlone(t *testing.T) {
	b := newBench(map[string]int{"fast": 3}, 3)
	b.alone = map[string]bool{"private": true, "secret": true}
	var mu sync.Mutex
	runs := map[string]int{}
	var wg sync.WaitGroup
	for _, name := range []string{"private", "secret", "open", "public"} {
		w := &workshop{project: name}
		for i := range 60 {
			wg.Go(func() {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if i%7 == 0 {
					cancel() // nobody wants the answer any more
				}
				if !b.begin(ctx, w, "fast", 0) {
					return
				}
				mu.Lock()
				runs[name]++
				for other, n := range runs {
					if other != name && n > 0 && (b.alone[name] || b.alone[other]) {
						t.Errorf("%s runs beside %s", name, other)
					}
				}
				mu.Unlock()
				time.Sleep(time.Millisecond)
				mu.Lock()
				runs[name]--
				mu.Unlock()
				b.end(w, "fast")
			})
		}
	}
	wg.Wait()
	if len(b.line) != 0 {
		t.Errorf("%d still in line", len(b.line))
	}
}
