package depot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"
)

// Activity is diagnostic only. Never include commands, keys, paths or credentials.
type Activity struct {
	Sent        int64  `json:"sent_bytes,omitempty"`
	Reused      int64  `json:"reused_bytes,omitempty"`
	Local       bool   `json:"local,omitempty"`
	Incremental bool   `json:"incremental,omitempty"`
	Previous    bool   `json:"previous,omitempty"`
	Pack        string `json:"pack,omitempty"`
	Result      string `json:"result"`
	Reason      string `json:"reason,omitempty"`
	Lookup      int64  `json:"lookup_ms,omitempty"`
	Upload      int64  `json:"upload_ms,omitempty"`
	Build       int64  `json:"build_ms,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
	Waited      bool   `json:"waited,omitempty"`
	Used        int64  `json:"used,omitempty"`
	Limit       int64  `json:"limit,omitempty"`
	Evicted     int64  `json:"evicted,omitempty"`
}

var packLabel = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

const Report = "TRIB_DEPOT_REPORT"

type activityKey struct{}

func observe(ctx context.Context, res *http.Response) {
	a, _ := ctx.Value(activityKey{}).(*Activity)
	if a == nil {
		return
	}
	if res.StatusCode == http.StatusNotFound && res.Header.Get("Retry-After") == "1" {
		a.Waited = true
	}
	a.Used, _ = strconv.ParseInt(res.Header.Get("Trib-Depot-Used"), 10, 64)
	a.Limit, _ = strconv.ParseInt(res.Header.Get("Trib-Depot-Limit"), 10, 64)
	a.Evicted, _ = strconv.ParseInt(res.Header.Get("Trib-Depot-Evicted"), 10, 64)
}

func (a Activity) report() {
	a.write(os.Getenv(Report))
}
func (a Activity) write(path string) {
	if path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0); err == nil {
			defer f.Close()
			_ = json.NewEncoder(f).Encode(a)
		}
	}
}

// Read a bounded sample from the original descriptor. A check can rewrite
// the file or its name, so accept only known outcomes and plausible numbers.
func Read(r io.Reader) []Activity {
	var entries []Activity
	dec := json.NewDecoder(io.LimitReader(r, 16<<10))
	for len(entries) < 16 {
		var a Activity
		if dec.Decode(&a) != nil {
			break
		}
		switch a.Result {
		case "hit", "miss", "fallback":
		default:
			continue
		}
		switch a.Reason {
		case "", "cold", "busy", "invalid", "unavailable", "output", "upload", "existing", "build":
		default:
			continue
		}
		if a.Pack != "" && !packLabel.MatchString(a.Pack) {
			continue
		}
		if min(a.Upload, a.Lookup, a.Build, a.Bytes, a.Sent, a.Reused, a.Used, a.Limit, a.Evicted) < 0 || max(a.Upload, a.Lookup, a.Build) > (24*time.Hour).Milliseconds() || max(a.Bytes, a.Sent) > maxObject+indexLimit || a.Reused > maxObject || a.Used > a.Limit || a.Limit > 1<<52 || a.Evicted > 1<<52 {
			continue
		}
		entries = append(entries, a)
	}
	return entries
}
