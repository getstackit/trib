package design

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// Each sample gets its own page and the same viewport. The page checks
// elapsed time and allocations and makes its measurements available locally.
func TestPagePerformance(t *testing.T) {
	b := open(t, findBrowser(t))
	server := httptest.NewServer(http.FileServer(http.Dir("../web")))
	t.Cleanup(server.Close)
	for _, count := range []int{100, 500, 1000} {
		size := strconv.Itoa(count)
		t.Run(size, func(t *testing.T) {
			faults, err := b.faults(server.URL+"/components/whole.html?benchmark="+size, 1440, 900)
			cannotTell(t, err)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range faults {
				t.Error(f)
			}
			var metrics struct {
				Result struct{ Value string }
			}
			if err := b.call(b.tab, "Runtime.evaluate", map[string]any{"expression": "document.getElementById('measurements').textContent"}, &metrics); err != nil {
				t.Fatal(err)
			}
			t.Log(metrics.Result.Value)

			// Count both V8 and the browser objects it keeps alive, including
			// detached nodes. Allow a fixed page cost plus space for each dot.
			budget := 8<<20 + count*(16<<10)
			var used int
			// A slow machine can still be tidying up. What leaks stays, however often we ask.
			for try := 0; try < 20 && (try == 0 || used > budget); try++ {
				if try > 0 {
					time.Sleep(250 * time.Millisecond)
				}
				if err := b.call(b.tab, "HeapProfiler.collectGarbage", nil, nil); err != nil {
					t.Fatal(err)
				}
				var heap struct {
					UsedSize             float64
					EmbedderHeapUsedSize float64
				}
				if err := b.call(b.tab, "Runtime.getHeapUsage", nil, &heap); err != nil {
					t.Fatal(err)
				}
				used = int(heap.UsedSize + heap.EmbedderHeapUsedSize)
			}
			t.Logf("retained heap %d KiB, budget %d KiB", used/1024, budget/1024)
			if used > budget {
				if times, err := b.slower(); err != nil {
					t.Fatal(err)
				} else if times > mostSlow {
					cannotTell(t, &tooSlow{times, "the dashboard retained too much memory"})
				}
				t.Errorf("the dashboard retained %d bytes, budget %d", used, budget)
			}
		})
	}
}
