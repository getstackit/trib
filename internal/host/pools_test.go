package host_test

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/host"
)

const privatePassword = "a separate password for private workers"

func TestWorkerPools(t *testing.T) {
	one, _ := project(t, "'true'")
	two, _ := project(t, "'true'")
	three, _ := project(t, "'true'")
	pools := fmt.Sprintf(`[{"name":"public","checks_only":true,"projects":["trib=%s","stackit=%s"]},
		{"name":"private","projects":["shop=%s"],"password":%q}]`, one, two, three, privatePassword)
	out := new(output)
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h, err := host.Open(host.Options{Dir: t.TempDir(), Out: out, Program: program, Watching: &host.Watching{}, PoolPassword: forWorkers, WorkPools: pools})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []host.Project{{Name: "trib", URL: three}, {Name: "unknown", URL: one}} {
		if err := h.Put(p); err == nil {
			t.Fatal("accepted a project outside the allowlist")
		}
	}
	for _, p := range []host.Project{{Name: "trib", URL: one}, {Name: "stackit", URL: two}, {Name: "shop", URL: three}} {
		if err := h.Put(p); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("child environment", func(t *testing.T) {
		t.Setenv("TRIB_WORK_POOLS", pools)
		if strings.Contains(strings.Join(h.Environment("trib"), "\n"), "TRIB_WORK_POOLS=") {
			t.Fatal("a project's watcher gets the pool passwords")
		}
	})
	srv := runHost(t, h, out)
	refs := "/work/git/info/refs?service=git-upload-pack"
	for _, tc := range []struct{ password, want, allowed, denied string }{
		{forWorkers, `["trib","stackit"]`, "trib", "shop"},
		{privatePassword, `["shop"]`, "shop", "stackit"},
	} {
		if code, body := ask(t, "GET", srv.URL+"/work/projects", tc.password, ""); code != 200 || strings.TrimSpace(body) != tc.want {
			t.Errorf("discovery: %d %s, want %s", code, body, tc.want)
		}
		eventually(t, tc.allowed+" listens", func() bool {
			code, _ := ask(t, "GET", srv.URL+"/p/"+tc.allowed+refs, tc.password, "")
			return code == http.StatusOK
		})
		for _, path := range []string{refs, "/work/next", "/work/job/1", "/work/answer/1", "/work/load"} {
			method := "POST"
			if path == refs {
				method = "GET"
			}
			if code, _ := ask(t, method, srv.URL+"/p/"+tc.denied+path, tc.password, ""); code != http.StatusUnauthorized {
				t.Errorf("got %d for %s of %s from another pool", code, path, tc.denied)
			}
		}
	}
	for _, pw := range []string{"", "other", h.WorkPassword("shop")} {
		for _, path := range []string{"/work/projects", "/p/shop" + refs} {
			if code, _ := ask(t, "GET", srv.URL+path, pw, ""); code != http.StatusUnauthorized {
				t.Errorf("got %d without a pool password at %s", code, path)
			}
		}
	}
	passed := func(url string) bool {
		return exec.Command("git", "ls-remote", "--exit-code", url, "refs/tags/confidence/fast").Run() == nil
	}
	startWorker(t, srv.URL, forWorkers)
	eventually(t, "both public checks pass", func() bool { return passed(one) && passed(two) })
	if passed(three) {
		t.Error("the public worker checked the private project")
	}
	startWorker(t, srv.URL, privatePassword)
	eventually(t, "the private check passes", func() bool { return passed(three) })
}

func TestInvalidWorkerPools(t *testing.T) {
	const first = `{"name":"public","projects":["one=/one"]}`
	const other = `{"name":"private","projects":["two=/two"],"password":"` + privatePassword + `"}`
	for _, raw := range []string{
		"null", "[]", " ", "[" + first + "] []", "[" + other + "]", "[" + first + "," + first + "]",
		"[" + first + "," + strings.Replace(other, "two=/two", "one=/two", 1) + "]",
		"[" + first + "," + strings.Replace(other, "private", "public", 1) + "]",
		"[" + first + "," + strings.Replace(other, privatePassword, "short", 1) + "]",
		"[" + first + "," + strings.Replace(other, privatePassword, forWorkers, 1) + "]",
		"[" + first + "," + strings.Replace(other, privatePassword, password, 1) + "]",
		"[" + first + "," + strings.Replace(other, "password", privatePassword, 1) + "]",
		"[" + first + `,{"name":"other","projects":["two=/two"]}]`,
		`[{"name":"public","projects":[] }]`,
		`[{"name":"public","projects":["one"]}]`,
	} {
		_, err := host.Open(host.Options{Dir: t.TempDir(), Watching: &host.Watching{PagePassword: password}, PoolPassword: forWorkers, WorkPools: raw})
		if err == nil || strings.Contains(err.Error(), privatePassword) {
			t.Errorf("unsafe pool configuration accepted or disclosed: %s", raw)
		}
	}
}
