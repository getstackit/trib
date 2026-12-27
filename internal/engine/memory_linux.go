package engine

import (
	"runtime"
	"syscall"
)

// readAs lets the current goroutine read about the programs of another user, for the rest of
// its life. In a container root may not, but it can become them.
func readAs(who *syscall.Credential) {
	if who == nil {
		return
	}
	// Only this thread changes. As it is never unlocked, it ends with the goroutine.
	runtime.LockOSThread()
	// An error leaves the coarser figure.
	syscall.Setfsgid(int(who.Gid))
	syscall.Setfsuid(int(who.Uid))
}
