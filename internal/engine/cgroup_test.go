package engine

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWorkerBuildQuota(t *testing.T) {
	for _, tt := range []struct {
		limit       string
		slots, want int
	}{
		{"max 100000", 1, 0}, {"invalid", 1, 0}, {"0 100", 2, 0}, {"1 0", 1, 0},
		{"50000 100000", 1, 1}, {"150000 100000", 2, 1}, {"200000 100000\n", 1, 2},
		{"550000 100000", 2, 2}, {"400000 100000", 2, 2},
	} {
		g := workerGroup{fstest.MapFS{"cpu.max": {Data: []byte(tt.limit)}}, "."}
		if got := g.buildJobs(tt.slots); got != tt.want {
			t.Errorf("%q with %d slots: got %d, want %d", tt.limit, tt.slots, got, tt.want)
		}
	}
	env := []string{"GOMAXPROCS=1", "OTHER=2"}
	if !slices.Equal(buildEnv(env, 0), env) || !slices.Equal(buildEnv(env, 3), []string{
		"GOMAXPROCS=1", "OTHER=2", "CARGO_BUILD_JOBS=3", "RAYON_NUM_THREADS=3", "MISE_JOBS=3", "CMAKE_BUILD_PARALLEL_LEVEL=3",
	}) {
		t.Fatal("changed an explicit setting or an unlimited environment")
	}
}

func TestWorkerBuildEnvironment(t *testing.T) {
	f := newFixture(t)
	local := newLocal(f.repo, 2)
	local.numbers = &slotNumbers{}
	files := fstest.MapFS{
		"cpu.max":        {Data: []byte("400000 100000")},
		"worker/cpu.max": {Data: []byte("max 100000")},
	}
	local.group = workerGroup{files, "worker"}
	job := Job{Check: "build", Commit: f.git("rev-parse", "HEAD"), Env: []string{},
		Command: `export RAYON_NUM_THREADS=7
echo "$CARGO_BUILD_JOBS $GOMAXPROCS $RAYON_NUM_THREADS $MISE_JOBS $CMAKE_BUILD_PARALLEL_LEVEL"`}
	run := func(want string) {
		t.Helper()
		var out bytes.Buffer
		res, err := local.Run(t.Context(), job, &out)
		if err != nil || !res.Passed() || out.String() != want {
			t.Fatalf("%+v, %v: %q", res, err, out.String())
		}
	}
	run("2 2 7 2 2\n")
	files["worker/cpu.max"].Data = []byte("100000 100000")
	run("1 1 7 1 1\n")
}

func TestSingleSlotCheckAffinity(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux affinity")
	}
	if _, err := exec.LookPath("taskset"); err != nil {
		t.Skip("taskset is unavailable")
	}
	if visible, prefix := checkCPUs(2, 1); len(prefix) != 0 || visible < 1 {
		t.Fatal("changed affinity for concurrent checks", prefix)
	}
	f := newFixture(t)
	local := newLocal(f.repo, 1)
	local.numbers = &slotNumbers{}
	local.group = workerGroup{fstest.MapFS{"cpu.max": {Data: []byte("100000 100000")}}, "."}
	job := Job{Check: "build", Commit: f.git("rev-parse", "HEAD"), Command: "grep ^Cpus_allowed_list: /proc/self/status"}
	var out bytes.Buffer
	res, err := local.Run(t.Context(), job, &out)
	cpus := strings.Fields(out.String())
	if err != nil || !res.Passed() || len(cpus) != 2 || strings.ContainsAny(cpus[1], ",-") {
		t.Fatalf("expected one visible CPU, got %q: %v", out.String(), err)
	}
}

func TestWorkerMemory(t *testing.T) {
	files := fstest.MapFS{"memory.max": {Data: []byte("4000000000")}}
	g := workerGroup{files, "."}
	for _, stat := range []string{"", "anon 3\nfile 4", "anon 3\nfile bad\nshmem 1", "anon -1\nfile 3\nshmem 0", "anon 1\nfile 2\nshmem 3"} {
		files["memory.stat"] = &fstest.MapFile{Data: []byte(stat)}
		if got := g.memory(); got != (WorkerMemory{}) {
			t.Fatalf("reported %+v from %q", got, stat)
		}
	}
	files["memory.stat"].Data = []byte("file 900000000\nfile_mapped 1234\nanon 100000000\nshmem 300000000\nkernel 112233\n")
	want := WorkerMemory{Application: 100e6, FilesystemCache: 600e6, Shared: 300e6}
	if got := g.memory(); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	delete(files, "memory.max")
	if got := g.memory(); got != (WorkerMemory{}) {
		t.Fatal("reported host memory")
	}
}

func TestWorkerMemoryReports(t *testing.T) {
	g := workerGroup{fstest.MapFS{"worker/memory.stat": {Data: []byte("anon 100000000\nfile 400000000\nshmem 100000000\n")}}, "worker"}
	got := make(chan Offer, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var offer Offer
		if err := json.NewDecoder(r.Body).Decode(&offer); err != nil {
			t.Error(err)
		}
		got <- offer
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	w := workshop{base: server.URL, client: server.Client(), group: g}
	if _, err := w.next(t.Context(), Offer{Name: "worker"}); err != nil {
		t.Fatal(err)
	}
	s := PoolStatus{Workers: []WorkerStatus{{Offer: <-got}}}
	if s.Workers[0].VisibleCPUs < 1 || !strings.Contains(s.String(), "worker application memory 100 MB, filesystem cache 300 MB, shared memory and tmpfs 100 MB") {
		t.Fatal(s.String())
	}
	var logs bytes.Buffer
	w.measure(&SentJob{}, serviceLogger(&logs, "worker"))()
	var event struct {
		Memory WorkerMemory `json:"worker_memory_at_end"`
	}
	if err := json.Unmarshal(logs.Bytes(), &event); err != nil || event.Memory != g.memory() {
		t.Fatalf("%s: %v", logs.String(), err)
	}
	data, err := json.Marshal(Offer{})
	if err != nil || bytes.Contains(data, []byte("worker_memory")) {
		t.Fatalf("worker without metrics: %s, %v", data, err)
	}
}
