package depot

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const password = "only depot and worker know this"

func TestProjectIsolation(t *testing.T) {
	s := &service{dir: t.TempDir(), secret: password, limit: 12, slots: make(chan struct{}, 2)}
	key := fmt.Sprintf("/v1/%064x", 1)
	a := Grant(password, "one", time.Now().Add(time.Minute))
	b := Grant(password, "two", time.Now().Add(time.Minute))
	call := func(token, method, path, data string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s got %d, want %d", method, path, rec.Code, want)
		}
		return rec.Body.String()
	}
	call("", "GET", "/health", "", 200)
	for _, invalid := range []string{"", a + "0", Grant(password, "one", time.Now().Add(-time.Minute)), Grant("wrong", "one", time.Now().Add(time.Minute))} {
		call(invalid, "GET", key, "", 401)
		call(invalid, "PUT", key, "output", 401)
	}
	call(a, "PUT", "/v1/../../file", "output", 404)
	call(a, "PUT", key, "too many bytes", 413)
	call(a, "PUT", key, "first", 201)
	call(a, "PUT", key, "second", 204)
	if got := call(a, "GET", key, "", 200); got != "first" {
		t.Fatal(got)
	}
	call(b, "GET", key, "", 404)
	call(b, "PUT", key, "12345678", 201)
	call(a, "GET", key, "", 404)
	call(b, "GET", key, "", 200)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.trim(0, true); err != nil || s.used != 8 {
		t.Fatalf("recount %d %v", s.used, err)
	}
}

func TestDepotRequiresPassword(t *testing.T) {
	if Serve(t.Context(), "localhost:0", t.TempDir(), "", 100) == nil {
		t.Fatal("accepted empty password")
	}
}

func TestDepotBusy(t *testing.T) {
	s := &service{dir: t.TempDir(), secret: password, limit: 12, slots: make(chan struct{})}
	req := httptest.NewRequest(http.MethodGet, "/v1/"+strings.Repeat("a", 64), nil)
	req.Header.Set("Authorization", "Bearer "+Grant(password, "one", time.Now().Add(time.Minute)))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatal(rec.Code)
	}
}

func TestDepotCapacity(t *testing.T) {
	for _, tc := range []struct {
		used, incoming, limit int64
		want                  bool
	}{
		{0, 0, 0, true},
		{7, 5, 12, true},
		{8, 5, 12, false},
		{-1, 0, 1, false},
		{1, -1, 1, false},
		{math.MaxInt64 - 1, 1, math.MaxInt64, true},
		{math.MaxInt64, 1, math.MaxInt64, false},
	} {
		if fits(tc.used, tc.incoming, tc.limit) != tc.want {
			t.Errorf("fits: %+v", tc)
		}
	}
}
