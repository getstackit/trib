package engine

import (
	"bytes"
	"slices"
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
