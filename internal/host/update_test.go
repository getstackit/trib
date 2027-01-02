package host_test

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/host"
)

func TestHostUpdate(t *testing.T) {
	t.Setenv("TRIB_VERSION", "1.0.0")
	t.Setenv(host.UpdateTokenVariable, "secret")
	t.Setenv("TRIB_PASSWORD", "page")
	h := open(t, t.TempDir(), io.Discard)
	h.Updater = filepath.Join(h.Dir, "updater")
	h.UpdateToken = "secret"
	if err := os.WriteFile(h.Updater, []byte(`#!/bin/sh
set -eu
test "$TRIB_UPDATE_TOKEN" = secret && test -z "${TRIB_PASSWORD:-}" || exit 1
cat >> calls
echo '{"latest":"1.1.0","notes":"https://example.org/notes","guide":"https://example.org/guide","can_apply":true}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	for _, watch := range []bool{false, true} {
		if strings.Contains(strings.Join(h.ProjectEnvironment(host.Project{Name: "shop"}, watch), "\n"), host.UpdateTokenVariable+"=") {
			t.Fatal("project received the token")
		}
	}
	handler := h.Handler()
	ask := func(method, path, pass, origin, version string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.SetBasicAuth("trib", pass)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		req.Header.Set("X-Trib-Update", version)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	const path = "/update/1.1.0"
	ask("GET", "/update.json", "", "", "", 401)
	ask("POST", path, password, "", "1.0.0", 409)
	for range 2 {
		if !strings.Contains(ask("GET", "/update.json", password, "", "", 200), `"latest":"1.1.0"`) {
			t.Fatal("no release")
		}
	}
	ask("POST", path, "", "", "1.0.0", 401)
	ask("POST", path, password, "https://elsewhere.test", "1.0.0", 403)
	ask("POST", path, password, "", "", 409)
	ask("POST", "/update/2.0.0", password, "", "1.0.0", 409)
	ask("POST", path, password, "", "1.0.0", 202)
	ask("POST", path, password, "", "1.0.0", 409)
	calls, err := os.ReadFile(filepath.Join(h.Dir, "calls"))
	if err != nil || strings.Count(string(calls), `"ask":"update"`) != 2 || strings.Count(string(calls), `"apply":"1.1.0"`) != 1 {
		t.Fatalf("%s %v", calls, err)
	}
}
