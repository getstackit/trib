package engine

import (
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

// A container can see its own cgroup as the mount root or a directory below it.
type workerGroup struct {
	root fs.FS
	dir  string
}

func currentGroup() workerGroup {
	data, _ := os.ReadFile("/proc/self/cgroup")
	root := os.DirFS("/sys/fs/cgroup")
	for line := range strings.Lines(string(data)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "0::/"); ok {
			dir := path.Clean(name)
			if fs.ValidPath(dir) {
				if _, err := fs.Stat(root, dir); err == nil {
					return workerGroup{root, dir}
				}
			}
			// A bind mount may already be rooted at the container.
			if _, err := fs.Stat(root, "cpu.max"); err == nil {
				return workerGroup{root, "."}
			}
		}
	}
	return workerGroup{}
}

func (g workerGroup) read(name string) string {
	if g.root == nil {
		return ""
	}
	data, _ := fs.ReadFile(g.root, path.Join(g.dir, name))
	return strings.TrimSpace(string(data))
}

// buildJobs shares the tightest visible cgroup v2 limit among all worker slots.
// Recheck at launch so a resized container needn't restart. Zero leaves tools alone.
func (g workerGroup) buildJobs(slots int) int {
	if slots < 1 {
		return 0
	}
	jobs := 0
	for g.dir != "" {
		fields := strings.Fields(g.read("cpu.max"))
		if len(fields) == 2 {
			quota, qerr := strconv.Atoi(fields[0])
			period, perr := strconv.Atoi(fields[1])
			if qerr == nil && perr == nil && quota > 0 && period > 0 {
				n := max(1, quota/period/slots)
				if jobs == 0 || n < jobs {
					jobs = n
				}
			}
		}
		if g.dir == "." {
			break
		}
		g.dir = path.Dir(g.dir)
	}
	return jobs
}

// Checks can still override these defaults through their environment or with.
func buildEnv(env []string, jobs int) []string {
	if jobs == 0 {
		return env
	}
	for _, key := range []string{"CARGO_BUILD_JOBS", "RAYON_NUM_THREADS", "GOMAXPROCS", "MISE_JOBS", "CMAKE_BUILD_PARALLEL_LEVEL"} {
		prefix := key + "="
		if !slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, prefix) }) {
			env = append(env, prefix+strconv.Itoa(jobs))
		}
	}
	return env
}

// WorkerMemory is one sample for the whole worker cgroup. Linux counts tmpfs
// and shared memory in file, so separate shmem before reporting disk cache.
type WorkerMemory struct {
	Application     Memory `json:"application_bytes"`
	FilesystemCache Memory `json:"filesystem_cache_bytes"`
	Shared          Memory `json:"shared_bytes"`
}

func (g workerGroup) memory() WorkerMemory {
	if g.dir == "." && g.read("memory.max") == "" {
		return WorkerMemory{} // avoid reporting the entire host at the hierarchy root
	}
	values := map[string]Memory{}
	for line := range strings.Lines(g.read("memory.stat")) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch name {
		case "anon", "file", "shmem":
			n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil || n < 0 {
				return WorkerMemory{}
			}
			values[name] = Memory(n)
		}
	}
	if len(values) != 3 || values["file"] < values["shmem"] {
		return WorkerMemory{}
	}
	return WorkerMemory{Application: values["anon"], FilesystemCache: values["file"] - values["shmem"], Shared: values["shmem"]}
}

func (m WorkerMemory) description() string {
	if m == (WorkerMemory{}) {
		return ""
	}
	text := ", worker application memory " + m.Application.String() + ", filesystem cache " + m.FilesystemCache.String()
	if m.Shared > 0 {
		text += ", shared memory and tmpfs " + m.Shared.String()
	}
	return text
}
