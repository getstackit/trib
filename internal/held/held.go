// Package held checks in tests that whoever calls a function holds the lock it needs.
package held

import (
	"sync"
	"testing"
)

// Must stops a test if nobody holds mu. It can't tell who does, so a test with only one
// goroutine at work finds more. Outside of tests it does nothing.
func Must(mu *sync.Mutex) {
	if testing.Testing() && mu.TryLock() {
		mu.Unlock()
		panic("this needs its caller to hold the lock")
	}
}
