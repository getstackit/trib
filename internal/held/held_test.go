package held

import (
	"sync"
	"testing"
)

func TestMust(t *testing.T) {
	var mu sync.Mutex
	mu.Lock()
	Must(&mu)
	mu.Unlock()
	defer func() {
		if recover() == nil {
			t.Error("nobody held it, and that went unnoticed")
		}
		if !mu.TryLock() {
			t.Error("the lock is taken now")
		}
	}()
	Must(&mu)
}
