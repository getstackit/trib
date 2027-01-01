//go:build !linux

package engine

import "runtime"

func checkCPUs(slots, jobs int) (int, []string) { return runtime.NumCPU(), nil }
