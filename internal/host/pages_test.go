package host_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/host"
)

// Two projects with a trib watch of their own, and a host that only shows them.
func TestOnlyPages(t *testing.T) {
	out := new(output)
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h, err := host.Open(host.Options{Dir: t.TempDir(), Password: password, Out: out, Program: program, OnlyPages: true})
	if err != nil {
		t.Fatal(err)
	}
	shop, clone := project(t, "'true'")
	other, _ := project(t, "'true'")
	for _, p := range []host.Project{{Name: "shop", URL: shop}, {Name: "a-later-one", URL: other}} {
		if err := h.Put(p); err != nil {
			t.Fatal(err)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); h.Run(ctx) }()
	srv := httptest.NewServer(h.Handler())
	t.Cleanup(func() {
		stop()
		<-done
		srv.CloseClientConnections()
		srv.Close()
		if t.Failed() {
			t.Log(out)
		}
	})
	eventually(t, "both pages answer", func() bool {
		one, _ := ask(t, "GET", srv.URL+"/p/shop/health", password, "")
		two, _ := ask(t, "GET", srv.URL+"/p/a-later-one/health", password, "")
		return one == http.StatusOK && two == http.StatusOK
	})

	if _, said := ask(t, "GET", srv.URL+"/projects.json", password, ""); strings.Contains(said, "password") || strings.Index(said, "shop") > strings.Index(said, "a-later-one") {
		t.Error("the list:", said)
	}
	for _, tt := range []struct {
		method, path, password string
		want                   int
	}{
		{"PUT", "/projects/new", password, http.StatusMethodNotAllowed},
		{"DELETE", "/projects/shop", password, http.StatusMethodNotAllowed},
		{"GET", "/connections.json", password, http.StatusNotFound},
		{"GET", "/p/shop/work/git/info/refs?service=git-upload-pack", h.WorkPassword("shop"), http.StatusUnauthorized},
		{"GET", "/", password, http.StatusOK},
		{"GET", "/host.js", password, http.StatusOK},
		// The first one was at the top once.
		{"GET", "/asked.json", password, http.StatusOK},
		{"GET", "/asked.json", "", http.StatusUnauthorized},
		{"POST", "/news", password, http.StatusNoContent},
		{"POST", "/hooks/forge", "", http.StatusUnauthorized},
	} {
		if code, said := ask(t, tt.method, srv.URL+tt.path, tt.password, "{}"); code != tt.want {
			t.Errorf("%s %s: %d %s", tt.method, tt.path, code, said)
		}
	}
	if len(h.Projects()) != 2 {
		t.Error(h.Projects())
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", srv.URL+"/commits/abc?at=1", nil)
	req.SetBasicAuth("ann", password)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if to := res.Header.Get("Location"); res.StatusCode != http.StatusSeeOther || to != "/p/shop/commits/abc?at=1" {
		t.Error("an old link:", res.Status, to)
	}

	// Its trib watch reports to it as before, from wherever that is.
	cmd := exec.Command(program, "watch", "-page", srv.URL)
	cmd.Dir, cmd.Env = clone, append(os.Environ(), "TRIB_PASSWORD="+password)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	eventually(t, "the page hears from its trib watch", func() bool {
		_, said := ask(t, "GET", srv.URL+"/p/shop/status.json", password, "")
		return strings.Contains(said, `"promotes":true`)
	})
}
