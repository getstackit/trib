package host_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/getstackit/trib/internal/host"
)

const forWorkers = "a password for all workers"

func watching(t *testing.T, w host.Watching, projects ...host.Project) (*host.Host, *httptest.Server) {
	t.Helper()
	out := new(output)
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h, err := host.Open(host.Options{Dir: t.TempDir(), Out: out, Program: program, Connector: program, Watching: &w, PoolPassword: forWorkers})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range projects {
		if err := h.Put(p); err != nil {
			t.Fatal(err)
		}
	}
	return h, runHost(t, h, out)
}

// One worker does the checks of two projects, and work lands in both.
func TestOneWorkerForAllProjects(t *testing.T) {
	t.Parallel()
	one, cloneOfOne := project(t, "'true'")
	two, cloneOfTwo := project(t, "'true'")
	_, srv := watching(t, host.Watching{Flags: []string{"-land"}, StatusPage: "https://trib.example.com"}, host.Project{Name: "one", URL: one}, host.Project{Name: "two", URL: two})

	startWorker(t, srv.URL, forWorkers)
	program, _ := os.Executable()

	for _, clone := range []string{cloneOfOne, cloneOfTwo} {
		git(t, clone, "checkout", "-q", "-b", "more")
		git(t, clone, "commit", "-q", "--allow-empty", "-m", "more")
		eventually(t, "it lands", func() bool {
			land := exec.Command(program, "land", "-wait", "5s")
			land.Dir = clone
			land.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_COMMITTER_NAME=a", "GIT_AUTHOR_EMAIL=a@example.invalid", "GIT_COMMITTER_EMAIL=a@example.invalid")
			said, err := land.CombinedOutput()
			return err == nil && strings.Contains(string(said), "landed on main")
		})
	}
}

// Without a page, the adapter that logs in goes by its own settings, and nobody else gets those.
func TestAWatcherLogsIn(t *testing.T) {
	const secret = "TRIB_ADAPTER_LOGIN_KEY"
	t.Setenv(secret, "opens everything")
	dir, _ := project(t, "'true'")
	h, srv := watching(t, host.Watching{}, host.Project{Name: "one", URL: private(t, dir)}, host.Project{Name: "two", URL: dir})
	for _, name := range []string{"one", "two"} {
		eventually(t, name+" listens", func() bool {
			code, _ := ask(t, "GET", srv.URL+"/p/"+name+"/work/git/info/refs?service=git-upload-pack", forWorkers, "")
			return code == http.StatusOK
		})
		if slices.ContainsFunc(h.Environment(name), func(kv string) bool { return strings.HasPrefix(kv, secret) }) {
			t.Error(name, "gets the key of the adapter that logs in")
		}
	}
	if _, err := os.Stat(h.LoginFile("two")); !os.IsNotExist(err) {
		t.Error("a project that git reaches by itself has a login:", err)
	}
}

func TestWhatWorkersCanReach(t *testing.T) {
	one, _ := project(t, "'true'")
	h, srv := watching(t, host.Watching{}, host.Project{Name: "one", URL: one}, host.Project{Name: "two", URL: one})
	refs := "/work/git/info/refs?service=git-upload-pack"
	eventually(t, "both listen", func() bool {
		a, _ := ask(t, "GET", srv.URL+"/p/one"+refs, forWorkers, "")
		b, _ := ask(t, "GET", srv.URL+"/p/two"+refs, forWorkers, "")
		return a == http.StatusOK && b == http.StatusOK
	})
	for _, tt := range []struct {
		path, password string
		want           int
	}{
		{"/work/projects", forWorkers, http.StatusOK},
		{"/work/projects", h.WorkPassword("one"), http.StatusUnauthorized},
		{"/work/projects", "", http.StatusUnauthorized},
		{refs, forWorkers, http.StatusNotFound}, // it has to say which project
		{"/p/two" + refs, h.WorkPassword("two"), http.StatusOK},
		{"/p/two" + refs, h.WorkPassword("one"), http.StatusUnauthorized},
		{"/p/three" + refs, forWorkers, http.StatusUnauthorized},
		{"/", forWorkers, http.StatusNotFound},
		{"/projects.json", forWorkers, http.StatusNotFound},
	} {
		if code, said := ask(t, "GET", srv.URL+tt.path, tt.password, ""); code != tt.want {
			t.Errorf("%s with %q: %d, want %d: %s", tt.path, tt.password, code, tt.want, said)
		}
	}
}

// What deploys one project doesn't reach the others, wherever it is in the list.
func TestOnlyTheNamedProjectCanDeploy(t *testing.T) {
	t.Setenv("TRIB_ADAPTER_RAILWAY_TOKEN", "deploys")
	t.Setenv("TRIB_ADAPTER_RAILWAY_SERVICES", "") // the image passes on what isn't set too
	t.Setenv("TRIB_ADAPTER_GITHUB_TOKEN", "reads")
	t.Setenv("TRIB_ADAPTER_LOGIN_KEY", "logs in")
	t.Setenv("TRIB_WORK_PASSWORD", forWorkers)
	for _, deploys := range []string{"one", "two", ""} {
		h, err := host.Open(host.Options{Dir: t.TempDir(), Out: new(output), Watching: &host.Watching{}, PoolPassword: forWorkers, Shared: "TRIB_ADAPTER_GITHUB_", Deploys: deploys})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"one", "two"} {
			if err := h.Put(host.Project{Name: name, URL: "https://example.invalid/" + name}); err != nil {
				t.Fatal(err)
			}
			env := h.Environment(name)
			if !slices.Contains(env, "TRIB_SECRETS_PROJECT="+name) {
				t.Error("missing project for secret policy")
			}
			if got := slices.Contains(env, "TRIB_ADAPTER_RAILWAY_TOKEN=deploys"); got != (name == deploys) {
				t.Errorf("with -deploys %q, %s has the token that deploys: %v", deploys, name, got)
			}
			if !slices.Contains(env, "TRIB_ADAPTER_GITHUB_TOKEN=reads") || slices.Contains(env, "TRIB_WORK_PASSWORD="+forWorkers) {
				t.Errorf("%s has the wrong secrets", name)
			}
		}
		withheld := slices.DeleteFunc(h.Withheld(), func(name string) bool {
			return name != "TRIB_ADAPTER_RAILWAY_TOKEN" && !strings.Contains(name, "LOGIN") && name != "TRIB_ADAPTER_RAILWAY_SERVICES"
		})
		if got := strings.Join(withheld, " "); deploys == "" && got != "TRIB_ADAPTER_RAILWAY_TOKEN" || deploys != "" && got != "" {
			t.Errorf("with -deploys %q, it says that nobody gets %q", deploys, got)
		}
	}
}

func TestPrivateWorkersOnDashboardHost(t *testing.T) {
	program, _ := os.Executable()
	out := new(output)
	o := host.Options{Dir: t.TempDir(), Out: out, Program: program, Password: password, Workers: ":7338"}
	for _, secret := range []string{"", "short", password} {
		o.PoolPassword = secret
		if _, err := host.Open(o); err == nil {
			t.Error("accepted worker password", secret)
		}
	}
	o.PoolPassword = forWorkers
	h, err := host.Open(o)
	if err != nil {
		t.Fatal(err)
	}
	page := runHost(t, h, out).URL
	workers := httptest.NewServer(h.ForWorkers())
	t.Cleanup(workers.Close) // Stop the worker before waiting for its long polls to end.
	list := workers.URL + "/work/projects"
	if code, said := ask(t, "GET", list, forWorkers, ""); code != http.StatusOK || strings.TrimSpace(said) != "[]" {
		t.Fatal(code, said)
	}
	for _, name := range []string{"one", "two"} {
		url, _ := project(t, "'true'")
		if code, said := ask(t, "PUT", page+"/projects/"+name, password, `{"url":"`+url+`"}`); code != http.StatusNoContent {
			t.Fatal(code, said)
		}
	}
	_, said := ask(t, "GET", page+"/projects.json", password, "")
	if strings.Contains(said, "password") || strings.Count(said, `"automatic":true`) != 2 || strings.Contains(said, `"landing":true`) {
		t.Fatal(said)
	}
	refs := "/p/two/work/git/info/refs?service=git-upload-pack"
	for _, tt := range []struct{ at, secret string }{
		{list, ""}, {list, password}, {list, h.WorkPassword("one")},
		{workers.URL + refs, h.WorkPassword("one")}, {workers.URL + refs, password},
		{page + refs, forWorkers}, {page + "/projects.json", forWorkers}, {page + "/work/projects", forWorkers},
	} {
		if code, _ := ask(t, "GET", tt.at, tt.secret, ""); code != http.StatusUnauthorized {
			t.Error(tt.at, code)
		}
	}
	startWorker(t, workers.URL, forWorkers)
	for _, p := range h.Projects() {
		eventually(t, p.Name+" passes", func() bool {
			return exec.Command("git", "ls-remote", "--exit-code", p.URL, "refs/tags/confidence/fast").Run() == nil
		})
	}
	if err := h.Drop("one"); err != nil {
		t.Fatal(err)
	}
	if _, said := ask(t, "GET", list, forWorkers, ""); strings.TrimSpace(said) != `["two"]` {
		t.Error(said)
	}
}

func TestDashboardDeploymentFollowsRepository(t *testing.T) {
	const url = "https://example.invalid/one/shop.git"
	t.Setenv("TRIB_ADAPTER_RAILWAY_TOKEN_STAGING", "deploys")
	t.Setenv("TRIB_ADAPTER_GITHUB_HOST", "forge")
	for _, deploys := range []string{"", url} {
		h, err := host.Open(host.Options{Dir: t.TempDir(), Shared: "TRIB_ADAPTER_GITHUB_", Deploys: deploys})
		if err != nil {
			t.Fatal(err)
		}
		for _, address := range []string{url, "https://example.invalid/two/shop.git"} {
			for _, watch := range []bool{true, false} {
				env := h.ProjectEnvironment(host.Project{Name: "shop", URL: address}, watch)
				if !slices.Contains(env, "TRIB_ADAPTER_GITHUB_HOST=forge") ||
					slices.Contains(env, "TRIB_ADAPTER_RAILWAY_TOKEN_STAGING=deploys") != (watch && address == deploys) {
					t.Errorf("wrong credentials for %s, watch=%t, deploys=%q", address, watch, deploys)
				}
			}
		}
	}
}
