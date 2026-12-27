package engine

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Memory is the most that the programs of a check held at the same time, in bytes. It is zero if
// that isn't known, as for a check that was over at once or ran on something else than Linux.
//
// It leaves out what belongs to files, since the system can take that back. That makes it what a
// machine has to have for the check to get through.
type Memory int64

const (
	megabyte Memory = 1e6
	gigabyte Memory = 1e9
)

func (m Memory) String() string {
	if m < 999.5e6 {
		return fmt.Sprintf("%d MB", m.megabytes())
	}
	return fmt.Sprintf("%.1f GB", float64(m)/float64(gigabyte))
}

func (m Memory) megabytes() int64 { return int64(math.Round(float64(m) / float64(megabyte))) }

const memoryField = "memory="

// afterMemory adds to a trailer how much memory the check needed.
func afterMemory(trailer string, m Memory) string {
	if m.megabytes() == 0 {
		return trailer
	}
	return fmt.Sprintf("%s %s%dMB", trailer, memoryField, m.megabytes())
}

// readMemory is the other way around. It is zero for what it doesn't understand.
func readMemory(value string) Memory {
	number, ok := strings.CutSuffix(value, "MB")
	n, err := strconv.ParseInt(number, 10, 32)
	if !ok || err != nil || n < 0 {
		return 0
	}
	return Memory(n) * megabyte
}

const (
	// A check that is over before the first look has no figure, and needed little.
	firstLook = 100 * time.Millisecond
	nextLook  = 500 * time.Millisecond
)

// watchMemory looks at a command and all that it starts, until the returned function is called.
// That returns the most they had. Peaks between two looks go unseen. They run as who, if that
// is somebody else.
func watchMemory(pid int, who *syscall.Credential) (stop func() Memory) {
	quit, most := make(chan struct{}), make(chan Memory, 1)
	go func() {
		readAs(who)
		f := family{root: pid, proc: "/proc"}
		var peak Memory
		timer := time.NewTimer(firstLook)
		defer timer.Stop()
		for {
			select {
			case <-quit:
				most <- peak
				return
			case <-timer.C:
				peak = max(peak, f.look(peak))
				timer.Reset(nextLook)
			}
		}
	}()
	return func() Memory {
		close(quit)
		return <-most
	}
}

// family is a command with all that it started, and all that those did.
type family struct {
	root int
	proc string
	// known has when each program began, since its number can be given to another later. One
	// that lost its parent still belongs here.
	known map[int]string
}

type process struct {
	parent, group int
	began         string
}

// look returns how much memory they have now, or something lower than the peak so far if it is
// below that anyway.
func (f *family) look(peak Memory) Memory {
	entries, err := os.ReadDir(f.proc)
	if err != nil {
		return 0 // not Linux
	}
	all, children := map[int]process{}, map[int][]int{}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(f.proc, e.Name(), "stat"))
		if err != nil {
			continue // it ended meanwhile
		}
		if p, ok := readProcess(data); ok {
			all[pid] = p
			children[p.parent] = append(children[p.parent], pid)
		}
	}
	now := map[int]string{}
	var add func(pid int)
	add = func(pid int) {
		if _, seen := now[pid]; seen {
			return
		}
		now[pid] = all[pid].began
		for _, child := range children[pid] {
			add(child)
		}
	}
	for pid, p := range all {
		// The command leads a process group, see Local.command.
		if pid == f.root || p.group == f.root || f.known[pid] == p.began {
			add(pid)
		}
	}
	f.known = now
	var most Memory
	each := make(map[int]Memory, len(now))
	for pid := range now {
		each[pid] = f.own(pid)
		most += each[pid]
	}
	if most <= peak {
		return 0
	}
	// Programs that were forked count what they still have in common once for each, as the
	// processes of a browser do. Telling that apart takes the system longer.
	var sum Memory
	for pid, own := range each {
		if part, ok := f.part(pid); ok {
			own = part
		}
		sum += own
	}
	return sum
}

// part is a program's part of what it has that isn't from a file, where what several have in
// common is divided among them. The system may not say.
func (f *family) part(pid int) (Memory, bool) {
	data, err := os.ReadFile(filepath.Join(f.proc, strconv.Itoa(pid), "smaps_rollup"))
	if err != nil {
		return 0, false
	}
	for line := range strings.Lines(string(data)) {
		if value, ok := strings.CutPrefix(line, "Pss_Anon:"); ok {
			kilobytes, err := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "kB")), 10, 64)
			return Memory(kilobytes) * 1024, err == nil
		}
	}
	return 0, false
}

// own is what one program has that isn't from a file, with all that it has in common with others.
func (f *family) own(pid int) Memory {
	data, err := os.ReadFile(filepath.Join(f.proc, strconv.Itoa(pid), "statm"))
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data)) // in pages: size, resident, shared, …
	if len(fields) < 3 {
		return 0
	}
	resident, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	shared, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return 0
	}
	return Memory(max(0, resident-shared) * int64(os.Getpagesize()))
}

// readProcess reads /proc/PID/stat. The program's name is in there in brackets, and can have
// spaces and brackets itself.
func readProcess(stat []byte) (p process, ok bool) {
	_, rest, ok := bytes.CutLast(stat, []byte(")"))
	if !ok {
		return p, false
	}
	const state, parent, group, began = 0, 1, 2, 19
	fields := strings.Fields(string(rest))
	if len(fields) <= began || fields[state] == "Z" {
		return p, false
	}
	p.began = fields[began]
	var err error
	if p.parent, err = strconv.Atoi(fields[parent]); err != nil {
		return p, false
	}
	p.group, err = strconv.Atoi(fields[group])
	return p, err == nil
}
