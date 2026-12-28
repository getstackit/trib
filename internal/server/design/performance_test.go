package design

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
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
		})
	}
}
