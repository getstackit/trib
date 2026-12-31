package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"time"

	"github.com/getstackit/trib/internal/engine"
)

// mutePath is where the page sends what somebody decided about a test.
const mutePath = "/mute"

// muteDesk holds what people decided about tests on the page until trib watch has done it.
type muteDesk struct{ desk[engine.MuteAsk] }

// waiting returns what trib watch hasn't done yet.
func (d *muteDesk) waiting(t *engine.Trib, branch string) (asks []engine.MuteAsk) {
	pending := d.pending()
	if len(pending) == 0 {
		return nil
	}
	all := t.Mutes(branch)
	for _, a := range pending {
		if !a.Settled(all) {
			asks = append(asks, a)
		}
	}
	return asks
}

// decide takes what somebody decided, if trib watch will do it.
func (d *muteDesk) decide(t *engine.Trib, branch string, tell func()) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var a engine.MuteAsk
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&a); err != nil {
			http.Error(w, "that isn't about a test", http.StatusBadRequest)
			return
		}
		if !d.open() {
			http.Error(w, "trib watch isn't asking this page which tests to mute", http.StatusConflict)
			return
		}
		a.By, a.Time = askedBy(r), time.Now().UTC().Truncate(time.Second)
		if a.Why = strings.Join(strings.Fields(a.Why), " "); a.Why == "" && !a.Off {
			http.Error(w, "say why, as others see that", http.StatusBadRequest)
			return
		}
		tests, err := t.Tests(branch)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		known := slices.ContainsFunc(tests.Muted, func(n engine.TestNews) bool {
			return a.ID() == n.Mute.ID()
		})
		if !known && !a.Off {
			known = slices.ContainsFunc(tests.Random, func(n engine.TestNews) bool {
				return a.ID() == n.ID()
			})
		}
		if !known {
			what := "only tests that fail at random can be muted, and this isn't one"
			if a.Off {
				what = "it isn't muted any more"
			}
			http.Error(w, what, http.StatusConflict)
			return
		}
		d.put(a, a.Time, a.About)
		tell()
		w.WriteHeader(http.StatusAccepted)
	}
}
