package depot

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// RoundTrip keeps requests on synctest's clock. A real listener would block it.
type leaseTransport struct {
	server *service
	key    chan string
}

func (tr leaseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	tr.server.ServeHTTP(rec, req)
	if req.Method == "GET" && rec.Code == 404 {
		select {
		case tr.key <- strings.TrimPrefix(req.URL.Path, "/v1/"):
		default:
		}
	}
	return rec.Result(), nil
}

func TestLongBuild(t *testing.T) {
	t.Chdir(t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		s := &service{dir: t.TempDir(), secret: password, limit: 2 << 20, slots: make(chan struct{}, 4)}
		keys := make(chan string, 1)
		old := transport
		transport = &http.Client{Transport: leaseTransport{s, keys}}
		defer func() { transport = old }()
		store := Open(Access("https://depot.test", password, "one"))
		done := make(chan error, 1)
		go func() {
			done <- Build(t.Context(), store, "go", "binary", nil, func() error {
				time.Sleep(78 * time.Second)
				return os.WriteFile("binary", []byte("built"), 0600)
			})
		}()
		key := <-keys
		start := time.Now()
		body, err := store.Get(t.Context(), key)
		if err != nil {
			t.Fatalf("peer gave up after %s: %v", time.Since(start), err)
		}
		defer body.Close()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(start); elapsed < 78*time.Second || elapsed > 80*time.Second {
			t.Fatalf("peer waited %s", elapsed)
		}
		if data, err := io.ReadAll(body); err != nil || len(data) == 0 {
			t.Fatalf("missing build: %v", err)
		}
	})
}

func TestRenewalBounds(t *testing.T) {
	s := new(service)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.buildingElsewhere("one", "builder", now) || s.renew("one", "peer", now) || s.renew("two", "builder", now) {
		t.Fatal("only the original builder may renew its key")
	}
	for i := 10; i < 90; i += 10 {
		if !s.renew("one", "builder", now.Add(time.Duration(i)*time.Second)) {
			t.Fatalf("lost active builder after %ds", i)
		}
	}
	end := now.Add(90 * time.Second)
	if !s.buildingElsewhere("one", "peer", end.Add(-time.Second)) || s.renew("one", "builder", end) || s.buildingElsewhere("one", "peer", end) {
		t.Fatal("renewal did not respect the hard limit")
	}
	if s.renew("one", "builder", end.Add(time.Second)) || s.renew("one", "peer", end.Add(30*time.Second)) {
		t.Fatal("stale renewal revived an expired hint")
	}
}
