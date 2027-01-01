package engine

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// A single-slot worker can give a check the whole quota. Tools that
// size their pools from CPU affinity otherwise see every host CPU.
func checkCPUs(slots, jobs int) (int, []string) {
	var allowed unix.CPUSet
	if unix.SchedGetaffinity(0, &allowed) != nil {
		return runtime.NumCPU(), nil
	}
	visible := allowed.Count()
	if slots != 1 || jobs < 1 || jobs >= visible {
		return visible, nil
	}
	taskset, err := exec.LookPath("taskset")
	if err != nil {
		return visible, nil
	}
	// The container can already be restricted to a non-contiguous set.
	var cpus []string
	for i := 0; len(cpus) < jobs; i++ {
		if allowed.IsSet(i) {
			cpus = append(cpus, strconv.Itoa(i))
		}
	}
	return jobs, []string{taskset, "--cpu-list", strings.Join(cpus, ",")}
}
