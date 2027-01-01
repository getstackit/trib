package host_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getstackit/trib/adapter"
	"github.com/getstackit/trib/internal/host"
)

// signIn is a made-up tool. What somebody can do in a repository is in its git config, and who
// comes back is whoever the code names.
var signIn = adapter.People{
	SignIn: func(_ context.Context, q adapter.SignInRequest) (adapter.SignInAnswer, error) {
		return adapter.SignInAnswer{Tool: "Forge", URL: "https://forge.example/?" + url.Values{"state": {q.State}}.Encode()}, nil
	},
	SignedIn: func(_ context.Context, q adapter.SignedInRequest) (adapter.SignedInAnswer, error) {
		return adapter.SignedInAnswer{ID: q.Query["code"], Name: q.Query["code"]}, nil
	},
	Person: func(ctx context.Context, q adapter.PersonRequest) (adapter.PersonAnswer, error) {
		at, err := exec.CommandContext(ctx, "git", "remote", "get-url", q.Remote).Output()
		if err != nil {
			return adapter.PersonAnswer{}, err
		}
		if q.ID == "" && q.Name == "" {
			public := true
			return adapter.PersonAnswer{Can: adapter.CanNothing, Public: &public}, nil
		}
		can, err := exec.CommandContext(ctx, "git", "-C", strings.TrimSpace(string(at)), "config", "test."+q.Name).Output()
		if err != nil {
			can = []byte(adapter.CanNothing)
		}
		if strings.TrimSpace(string(can)) == "broken" {
			return adapter.PersonAnswer{}, errors.New("the app isn't installed there")
		}
		private := false // so that whoever can read may look
		return adapter.PersonAnswer{Can: strings.TrimSpace(string(can)), Public: &private}, nil
	},
}

// visitor is somebody's browser.
type visitor struct {
	t *testing.T
	*http.Client
	at string
}

func (v visitor) do(method, path string) (code int, said, to string) {
	v.t.Helper()
	req, err := http.NewRequest(method, v.at+path, strings.NewReader("{}"))
	if err != nil {
		v.t.Fatal(err)
	}
	req.Header.Set("Trib-Person", "somebody-else") // which changes nothing
	res, err := v.Do(req)
	if err != nil {
		v.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), res.Header.Get("Location")
}

// comeIn signs somebody in on the way to a page.
func comeIn(t *testing.T, at, name, view string) (v visitor, code int, to string) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	v = visitor{t, &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, at}
	_, _, to = v.do("GET", "/sign-in?to="+url.QueryEscape(view))
	tool, err := url.Parse(to)
	if err != nil || tool.Host != "forge.example" {
		t.Fatalf("sent to %q: %v", to, err)
	}
	code, _, to = v.do("GET", "/signed-in?"+url.Values{"code": {name}, "state": {tool.Query().Get("state")}}.Encode())
	return v, code, to
}

// signingIn has a host with two projects that people sign in to, and returns where it is.
func signingIn(t *testing.T, public ...string) string {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	people := filepath.Join(t.TempDir(), "trib-people-test")
	if err := os.Symlink(program, people); err != nil {
		t.Fatal(err)
	}
	out := new(output)
	h, err := host.Open(host.Options{Dir: t.TempDir(), Password: password, Out: out, Program: program, OnlyPages: true, People: people, Public: public})
	if err != nil {
		t.Fatal(err)
	}
	can := map[string]map[string]string{
		"shop":   {"ann": adapter.CanPush, "bob": adapter.CanRead, "dee": "broken"},
		"secret": {"ann": adapter.CanPush, "cat": adapter.CanPush},
	}
	for _, name := range []string{"shop", "secret"} {
		at, _ := project(t, "'true'")
		for who, what := range can[name] {
			git(t, at, "config", "test."+who, what)
		}
		if err := h.Put(host.Project{Name: name, URL: at}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.OpenPeople(t.Context()); err != nil {
		t.Fatal(err)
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
		one, _ := ask(t, "GET", srv.URL+"/p/shop/asked.json", password, "")
		two, _ := ask(t, "GET", srv.URL+"/p/secret/asked.json", password, "")
		return one == http.StatusOK && two == http.StatusOK
	})
	return srv.URL
}

func TestPeopleSeeOnlyTheirProjects(t *testing.T) {
	at := signingIn(t)
	ann, code, to := comeIn(t, at, "ann", "/p/secret/commits/abc?at=1")
	if code != http.StatusSeeOther || to != "/p/secret/commits/abc?at=1" {
		t.Fatal("ann came back to", code, to)
	}
	bob, code, to := comeIn(t, at, "bob", "https://elsewhere.example/")
	if code != http.StatusSeeOther || to != "/" {
		t.Fatal("bob came back to", code, to)
	}
	cat, _, _ := comeIn(t, at, "cat", "/")
	if _, code, _ := comeIn(t, at, "eve", "/"); code != http.StatusForbidden {
		t.Error("eve got in:", code)
	}
	if _, code, _ := comeIn(t, at, "dee", "/"); code != http.StatusBadGateway && code != http.StatusForbidden {
		t.Error("dee got in:", code)
	}

	for _, tt := range []struct {
		who     visitor
		list    string
		see     []string
		dontSee []string
	}{
		{ann, "shop secret", []string{"/", "/host.js", "/page/page.css", "/p/shop/", "/p/secret/", "/p/secret/status.json", "/status.json"}, []string{"/p/missing/"}},
		{bob, "shop", []string{"/", "/p/shop/", "/p/shop/status.json", "/status.json"}, []string{"/p/secret/", "/p/secret/status.json", "/p/secret/page.js", "/p/missing/"}},
		// Whoever can only see the second one gets nothing of the first at the top either.
		{cat, "secret", []string{"/", "/p/secret/", "/p/secret/status.json"}, []string{"/p/shop/", "/status.json", "/commits/abc", "/events.json",
			"/p%2Fsecret/status.json", "/p%2Fsecret%2F..%2F..%2Fstatus.json", "/p/secret%2F..%2Fshop/status.json", "/p/secret/%2e%2e/shop/status.json"}},
	} {
		_, said, _ := tt.who.do("GET", "/projects.json")
		for _, name := range []string{"shop", "secret"} {
			if strings.Contains(said, `"name":"`+name+`"`) != strings.Contains(tt.list, name) {
				t.Errorf("%s: the list is %s", tt.list, said)
			}
		}
		for _, path := range tt.see {
			if code, said, _ := tt.who.do("GET", path); code != http.StatusOK {
				t.Errorf("%s: GET %s: %d %s", tt.list, path, code, said)
			}
		}
		absent := ""
		for i, path := range append([]string{"/p/missing/x"}, tt.dontSee...) {
			code, said, to := tt.who.do("GET", path)
			if code == http.StatusOK || strings.Contains(said, `"commits"`) || code >= 300 && code < 400 && !strings.HasSuffix(to, "/shop/status.json") {
				t.Errorf("%s: GET %s: %d %s %s", tt.list, path, code, to, said)
			}
			if i == 0 {
				absent = fmt.Sprint(code, said)
			} else if path == "/p/secret/status.json" && fmt.Sprint(code, said) != absent {
				t.Errorf("it shows that there is a project: %d %s, and otherwise %s", code, said, absent)
			}
		}
	}

	// The project's page knows who is there, and it is them who signed in and not who they say.
	if _, said, _ := ann.do("GET", "/p/shop/"); !strings.Contains(said, `data-person="ann"`) || strings.Contains(said, "data-looks") {
		t.Error("ann isn't on the page")
	}
	if _, said, _ := bob.do("GET", "/p/shop/"); !strings.Contains(said, `data-person="bob" data-looks`) {
		t.Error("bob isn't on the page")
	}
	if _, said, _ := bob.do("GET", "/"); !strings.Contains(said, `data-person="bob"`) {
		t.Error("bob isn't on the list")
	}
	if code, said, _ := bob.do("POST", "/p/shop/promote"); code != http.StatusForbidden {
		t.Error("bob can promote:", code, said)
	}
	if code, said, _ := ann.do("POST", "/p/shop/promote"); code == http.StatusForbidden || code == http.StatusUnauthorized {
		t.Error("ann can't promote:", code, said)
	}

	// The password is for programs.
	for path, want := range map[string]int{"/p/shop/asked.json": 200, "/asked.json": 200, "/p/shop/": 401, "/p/shop/status.json": 401, "/projects.json": 401, "/": 401} {
		if code, _ := ask(t, "GET", at+path, password, ""); code != want {
			t.Errorf("with the password, %s: %d", path, code)
		}
	}
	if code, _, _ := ann.do("GET", "/p/shop/asked.json"); code != http.StatusUnauthorized {
		t.Error("ann can take what trib watch is asked:", code)
	}

	if code, _, _ := ann.do("POST", "/p/shop/sign-out"); code != http.StatusNoContent {
		t.Error("signing out:", code)
	}
	if code, _, _ := ann.do("GET", "/projects.json"); code != http.StatusUnauthorized {
		t.Error("ann is still signed in:", code)
	}
}

func TestGuestsSeeOnlyPublicProjects(t *testing.T) {
	at := signingIn(t, "shop")
	guest := visitor{t, &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, at}
	eve, code, _ := comeIn(t, at, "eve", "/")
	if code != http.StatusSeeOther {
		t.Fatal("eve can't sign in:", code)
	}
	for name, who := range map[string]visitor{"a guest": guest, "eve": eve} {
		if code, said, _ := who.do("GET", "/projects.json"); code != http.StatusOK || !strings.Contains(said, `"name":"shop"`) || strings.Contains(said, "secret") || strings.Contains(said, `"url":"/`) || strings.Contains(said, `"work":`) {
			t.Errorf("%s: the list is %d %s", name, code, said)
		}
		for _, path := range []string{"/", "/host.js", "/page/page.css", "/p/shop/", "/p/shop/page.js", "/p/shop/status.json", "/status.json"} {
			if code, said, _ := who.do("GET", path); code != http.StatusOK {
				t.Errorf("%s: GET %s: %d %s", name, path, code, said)
			}
		}
		for _, path := range []string{"", "/", "/status.json", "/page.js", "/live", "/commits/abc"} {
			code, said, _ := who.do("GET", "/p/secret"+path)
			absent, other, _ := who.do("GET", "/p/missing"+path)
			if code != http.StatusUnauthorized || code != absent || strings.ReplaceAll(said, "secret", "missing") != other {
				t.Errorf("%s: /p/secret%s gives %d, and %d for one that isn't there", name, path, code, absent)
			}
		}
		for _, path := range []string{"/p/shop/asked.json", "/p/shop/metrics", "/p/shop/changes.jsonl?on=main", "/p/shop/watch.jsonl"} {
			if code, _, _ := who.do("GET", path); code == http.StatusOK {
				t.Errorf("%s gets %s", name, path)
			}
		}
		if code, _, _ := who.do("POST", "/p/shop/promote"); code != http.StatusUnauthorized && code != http.StatusForbidden {
			t.Errorf("%s promotes: %d", name, code)
		}
		if code, said, _ := who.do("GET", "/p/shop/code.json?of=nothing"); code != http.StatusBadRequest || said != "trib can't show that\n" {
			t.Errorf("%s learns why: %d %s", name, code, said)
		}
	}
	for _, path := range []string{"/", "/p/shop/"} {
		if _, said, _ := guest.do("GET", path); !strings.Contains(said, `data-person="" data-guest data-looks`) {
			t.Error("the page doesn't know that it is a guest at", path)
		}
	}
	if _, said, _ := eve.do("GET", "/p/shop/"); !strings.Contains(said, `data-person="eve" data-looks`) {
		t.Error("eve isn't on the page")
	}
	ann, _, _ := comeIn(t, at, "ann", "/")
	if code, _, _ := ann.do("GET", "/p/secret/status.json"); code != http.StatusOK {
		t.Error("ann can't see the other project:", code)
	}
	if code, said, _ := ann.do("POST", "/p/shop/promote"); code == http.StatusForbidden || code == http.StatusUnauthorized {
		t.Error("ann can't promote:", code, said)
	}
}
