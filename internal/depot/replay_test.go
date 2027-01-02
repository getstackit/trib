package depot

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

var depotCases = flag.String("sim.depot", "", "Depot counterexamples from TLC")
var depotTrace = flag.String("sim.depotTrace", "", "write Depot observations")

type depotRow struct {
	Action string
	Worker int
	Reply  string
	Object int
}

type upload struct {
	body   *io.PipeWriter
	status chan int
}

// Delay a HEAD after ServeHTTP records its start but before it checks the lease.
type delayedHeaders struct {
	*httptest.ResponseRecorder
	delay time.Duration
}

func (w *delayedHeaders) Header() http.Header {
	time.Sleep(w.delay)
	w.delay = 0
	return w.ResponseRecorder.Header()
}

// Drive the HTTP handler directly so the real build window can elapse on
// synctest's clock. Hold uploads between the first byte and the final link.
func replayDepot(t *testing.T, actions []string) []depotRow {
	t.Helper()
	var rows []depotRow
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		start := func() *service {
			s := &service{dir: dir, secret: password, limit: 2, slots: make(chan struct{}, 4)}
			if err := s.recoverStorage(); err != nil {
				t.Fatal(err)
			}
			return s
		}
		s := start()
		key := strings.Repeat("a", 64)
		grant := Grant(password, "demo", time.Now().Add(time.Hour))
		scope, _, _ := strings.Cut(grant, ".")
		file := filepath.Join(dir, scope+"-"+key)
		call := func(server *service, method, k string, body io.Reader) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, "/v1/"+k, body)
			r.Header.Set("Authorization", "Bearer "+grant)
			if method == "GET" || method == "HEAD" {
				r.Header.Set(builderHeader, "builder")
			}
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, r)
			return rec
		}
		pending := map[int]upload{}
		missed := map[int]bool{}
		abort := func(w int) {
			u, ok := pending[w]
			if !ok {
				return
			}
			u.body.CloseWithError(io.ErrUnexpectedEOF)
			if code := <-u.status; code != http.StatusBadRequest {
				t.Errorf("interrupted upload returned %d", code)
			}
			delete(pending, w)
		}
		var restore func() string
		defer func() {
			for w := range pending {
				abort(w)
			}
		}()
		for _, step := range actions {
			action := strings.TrimRight(step, "12")
			w, _ := strconv.Atoi(step[len(action):])
			row := depotRow{Action: action, Worker: w}
			switch action {
			case "Probe":
				f, err := os.Open(file)
				if err == nil {
					f.Close()
				}
				if !os.IsNotExist(err) {
					t.Fatalf("expected initial miss, got %v", err)
				}
				missed[w] = true
				row.Reply = "miss"
			case "Lookup":
				if missed[w] {
					delete(missed, w)
					f, busy := s.openAfterMiss(file, "builder")
					switch {
					case f != nil:
						data, err := io.ReadAll(f)
						f.Close()
						if err != nil || string(data) != fmt.Sprintf("%d!", rows[len(rows)-1].Object) {
							t.Fatalf("reopened %q: %v", data, err)
						}
						row.Reply = "hit"
					case busy:
						row.Reply = "wait"
					default:
						row.Reply = "build"
					}
					break
				}
				r := call(s, "GET", key, nil)
				switch r.Code {
				case 200:
					row.Reply = "hit"
				case 404:
					row.Reply = "build"
					if r.Header().Get("Retry-After") == "1" {
						row.Reply = "wait"
					}
				default:
					t.Fatalf("lookup: %d", r.Code)
				}
			case "SlowRenew":
				time.Sleep(20 * time.Second)
				req := httptest.NewRequest("HEAD", "/v1/"+key, nil)
				req.Header.Set("Authorization", "Bearer "+grant)
				req.Header.Set(builderHeader, "builder")
				rec := &delayedHeaders{httptest.NewRecorder(), 11 * time.Second}
				s.ServeHTTP(rec, req)
				switch rec.Code {
				case http.StatusNotFound:
					row.Reply = "expired"
				case http.StatusNoContent:
					row.Reply = "renewed"
				default:
					t.Fatalf("delayed renewal: %d", rec.Code)
				}
			case "Renew":
				time.Sleep(20 * time.Second)
				if code := call(s, "HEAD", key, nil).Code; code != http.StatusNoContent {
					t.Fatalf("renewal: %d", code)
				}
			case "Stage":
				reader, writer := io.Pipe()
				u := upload{writer, make(chan int, 1)}
				pending[w] = u
				go func(server *service) {
					defer reader.Close()
					u.status <- call(server, "PUT", key, reader).Code
				}(s)
				if _, err := fmt.Fprint(writer, w); err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				row.Reply = "staged"
			case "Publish":
				u, ok := pending[w]
				if !ok {
					t.Fatalf("no staged upload for %d", w)
				}
				if _, err := io.WriteString(u.body, "!"); err != nil {
					t.Fatal(err)
				}
				u.body.Close()
				delete(pending, w)
				switch status := <-u.status; status {
				case 201:
					row.Reply = "stored"
				case 204:
					row.Reply = "duplicate"
				default:
					t.Fatalf("publish: %d", status)
				}
			case "Abandon":
				abort(w)
				row.Reply = "gone"
			case "Expire":
				time.Sleep(buildWindow)
			case "ReadIndex":
				restore = indexReader(t, file)
			case "Restore":
				row.Reply = restore()
			case "Evict":
				if r := call(s, "PUT", strings.Repeat("b", 64), strings.NewReader("xx")); r.Code != 201 {
					t.Fatalf("eviction: %d", r.Code)
				}
			case "Restart":
				clear(missed)
				for id := range pending {
					abort(id)
				}
				// Leave a partial file as a killed process would.
				tmp := filepath.Join(dir, ".upload-interrupted")
				if err := os.WriteFile(tmp, []byte("x"), 0600); err != nil {
					t.Fatal(err)
				}
				s = start()
				if _, err := os.Stat(tmp); !os.IsNotExist(err) {
					t.Fatal("orphan survived restart")
				}
			default:
				t.Fatalf("unexpected step %q", step)
			}
			// Observe the published name without creating a new miss hint. A GET
			// of any present file must serve that exact payload.
			data, err := os.ReadFile(file)
			if err == nil {
				if string(data) != "1!" && string(data) != "2!" {
					t.Fatalf("partial object %q after %s", data, step)
				}
				row.Object = int(data[0] - '0')
				if r := call(s, "HEAD", key, nil); r.Code != http.StatusNotFound {
					t.Fatalf("published object still has a renewable hint after %s", step)
				}
				r := call(s, "GET", key, nil)
				if r.Code != 200 || r.Body.String() != string(data) {
					t.Fatalf("served %q, disk %q", r.Body, data)
				}
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			rows = append(rows, row)
		}
	})
	return rows
}

// Map the two-byte service fixture to a real compressed part. If the
// published name disappears or changes, that part is no longer available.
func indexReader(t *testing.T, file string) func() string {
	t.Helper()
	expected, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "entry"), expected, 0600); err != nil {
		t.Fatal(err)
	}
	index := directory(t.TempDir())
	s := snapshot{blobs: directory(t.TempDir())}
	if err := s.publish(t.Context(), index, source, "index", &Activity{}); err != nil {
		t.Fatal(err)
	}
	return func() string {
		current, err := os.ReadFile(file)
		if err != nil || string(current) != string(expected) {
			s.blobs = directory(t.TempDir())
		}
		target := filepath.Join(t.TempDir(), "checkout")
		if err := restoreIndex(t.Context(), &s, index, target, &Activity{}); err != nil {
			if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if _, err := os.Lstat(target); !os.IsNotExist(err) {
				t.Fatal("partial cache installed")
			}
			return "miss"
		}
		data, err := os.ReadFile(filepath.Join(target, "entry"))
		if err != nil || string(data) != string(expected) {
			t.Fatal("wrong part installed")
		}
		return "hit"
	}
}

func TestDepotCounterexamples(t *testing.T) {
	cases := []struct {
		Fault   string
		Actions []string
	}{
		{"incomplete", strings.Fields("Lookup1 Stage1 Publish1 ReadIndex Evict Restore")},
		{"partial", strings.Fields("Lookup1 Stage1")},
		{"overwrite", strings.Fields("Lookup1 Stage1 Expire Lookup2 Stage2 Publish2 Publish1")},
		{"lost", strings.Fields("Lookup1 Stage1 Publish1 Restart")},
		{"clock", strings.Fields("Lookup1 SlowRenew1")},
		{"stale", strings.Fields("Probe1 Lookup2 Stage2 Publish2 Lookup1")},
		{"timeout", strings.Fields("Lookup1 Lookup2 Abandon1 Expire Lookup2")},
	}
	if *depotCases != "" {
		if err := json.Unmarshal([]byte(*depotCases), &cases); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cases {
		t.Run(c.Fault, func(t *testing.T) {
			rows := replayDepot(t, c.Actions)
			if len(rows) < 2 {
				t.Fatal("missing steps")
			}
			before, last := rows[len(rows)-2], rows[len(rows)-1]
			var ok bool
			switch c.Fault {
			case "incomplete":
				ok = last.Action == "Restore" && last.Reply == "miss"
			case "partial":
				ok = last.Action == "Stage" && last.Object == before.Object
			case "overwrite":
				ok = last.Reply == "duplicate" && before.Object != 0 && before.Object != last.Worker && last.Object == before.Object
			case "lost":
				ok = last.Action == "Restart" && before.Object != 0 && last.Object == before.Object
			case "clock":
				ok = last.Action == "SlowRenew" && last.Reply == "expired"
			case "stale":
				ok = last.Action == "Lookup" && last.Reply == "hit" && before.Object != 0 && last.Object == before.Object
			case "timeout":
				ok = last.Reply == "build" && last.Action == "Lookup" && sawWait(rows, last.Worker)
			}
			if !ok {
				t.Fatalf("unexpected %s replay: %+v", c.Fault, rows)
			}
		})
	}
}

func sawWait(rows []depotRow, w int) bool {
	for _, r := range rows {
		if r.Worker == w && r.Reply == "wait" {
			return true
		}
	}
	return false
}

func TestDepotTrace(t *testing.T) {
	var traces [][]depotRow
	for _, steps := range []string{
		"Lookup1 Lookup2 SlowRenew1 Lookup2 Abandon1 Stage2 Publish2",
		"Probe1 Lookup2 Stage2 Publish2 Lookup1",
		"Lookup1 Renew Renew Lookup2 Stage1 Publish1 Lookup2",
		"Lookup1 Stage1 Lookup2 Publish1 Lookup2 ReadIndex Evict Restore",
		"Lookup1 Stage1 Lookup2 Publish1 Lookup2 ReadIndex Restart Restore",
		"Lookup1 Lookup2 Abandon1 Expire Lookup2 Stage2 Publish2",
		"Lookup1 Stage1 Expire Lookup2 Stage2 Publish2 Publish1 Restart",
		"Lookup1 Stage1 Expire Lookup2 Stage2 Publish1 Evict Publish2",
		"Lookup2 Stage2 Restart Lookup1 Stage1 Publish1",
	} {
		traces = append(traces, replayDepot(t, strings.Fields(steps)))
	}
	if *depotTrace != "" {
		data, err := json.Marshal(traces)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(*depotTrace, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
