// Package design has only a test of how the page looks. It is apart from the server, so that a
// change to the rest of trib doesn't run it again.
package design

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/getstackit/trib/internal/httpx"
)

// browserVariable names the browser that TestPageDesign opens the page in, or is "find" to
// look for one. Without it that test is left out, because most machines need no browser.
const browserVariable = "TRIB_BROWSER"

// The page measures itself, see ../web/components/design.js. This opens it in the looks that
// people see it in and fails with what it found.
func TestPageDesign(t *testing.T) {
	t.Parallel()
	path := findBrowser(t)
	files := http.FileServer(http.Dir("../web"))
	mux := http.NewServeMux()
	mux.Handle("/", files)
	serve := func(at string, styles []byte) {
		mux.HandleFunc(at, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			w.Write(styles)
		})
	}
	serve("/host/host.css", ownFont(t, "../host/host.css"))
	for _, dir := range []string{"", "styles/", "parts/"} {
		sheets, err := filepath.Glob("../web/" + dir + "*.css")
		if err != nil || len(sheets) == 0 {
			t.Fatalf("found no styles in %q: %v", dir, err)
		}
		for _, file := range sheets {
			styles := ownFont(t, file)
			serve("/"+dir+filepath.Base(file), styles)
			serve("/host/page/"+dir+filepath.Base(file), styles)
		}
	}
	mux.Handle("/fonts/", http.FileServer(http.Dir("testdata")))
	// The page of trib host has the same styles, so it can break by a change to them.
	mux.Handle("/host/", http.StripPrefix("/host/", http.FileServer(http.Dir("../host"))))
	mux.Handle("/host/page/", http.StripPrefix("/host/page/", files))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.PageHeaders(w.Header(), "'none'")
		w.Header().Set("Content-Security-Policy", w.Header().Get("Content-Security-Policy")+"; font-src 'self'")
		// These files stay the same for the whole run. Each browser starts with an empty cache.
		switch r.Header.Get("Sec-Fetch-Dest") {
		case "script", "style", "font":
			w.Header().Set("Cache-Control", "max-age=3600")
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	type size struct{ width, height int }
	wide, phone, full := size{1280, 900}, size{390, 844}, size{1440, 900}
	const shaky = "test+test+TestCheckoutRetriesThePaymentUntilTheBankAnswers"
	type look struct {
		name, path string
		size       size
	}
	looks := []look{
		{"parts, light", "components/?check&theme=light", wide},
		{"parts, dark", "components/?check&theme=dark", wide},
		{"parts, narrow phone", "components/?check&theme=light", size{320, 844}},
		{"parts, narrow desktop", "components/?check&theme=dark", size{900, 900}},
		{"parts, wide desktop", "components/?check&theme=light", full},
		{"parts, phone", "components/?check&width=phone", phone},
		{"channels", "components/whole.html?check&state=environments&at=releases", wide},
		{"two apps", "components/whole.html?check&state=apps&at=releases", wide},
		{"two apps, phone", "components/whole.html?check&state=apps", phone},
		{"many apps, phone", "components/whole.html?check&state=manyApps", phone},
		{"enter a version", "components/whole.html?check&press&state=versioned", phone},
		{"enter a version, dark desktop", "components/whole.html?check&press&state=versioned&theme=dark", wide},
		{"review a candidate", "components/whole.html?check&press&state=environments&at=releases", phone},
		{"channels, dark phone", "components/whole.html?check&state=environments&at=releases&theme=dark&open=checks+production", phone},
		{"healthy", "components/whole.html?check&state=healthy", wide},
		{"healthy, phone", "components/whole.html?check&state=healthy", phone},
		{"one piece is queued, phone", "components/whole.html?check&state=one", phone},
		{"somebody signed in", "components/whole.html?check&press&state=busy&person=ann", wide},
		{"somebody signed in, narrow window", "components/whole.html?check&state=busy&person=ann", size{900, 800}},
		{"one of several projects", "components/whole.html?check&press&state=busy&person=ann&hosted", wide},
		{"long project name", "components/whole.html?check&press&state=busy&person=ann&hosted", size{900, 800}},
		{"long project name, phone", "components/whole.html?check&press&state=busy&person=ann&hosted", size{320, 844}},
		{"one of several projects, phone", "components/whole.html?check&press&state=busy&person=ann&hosted", phone},
		{"somebody signed in, dark phone", "components/whole.html?check&press&state=busy&person=ann&theme=dark", phone},
		{"events over work", "components/whole.html?check&press&state=busy&overlay", size{1100, 900}},
		{"busy", "components/whole.html?check&state=busy", wide},
		{"paused", "components/whole.html?check&state=paused", wide},
		{"paused, phone", "components/whole.html?check&state=paused", phone},
		{"busy, dark", "components/whole.html?check&state=busy&theme=dark", wide},
		{"wide", "components/whole.html?check&state=busy", full},
		{"three stage labels and a time", "components/whole.html?check&state=broken", size{1100, 900}},
		{"narrowest with a search field, broken", "components/whole.html?check&state=broken", size{1400, 900}},
		{"panel, hotfix is ready", "components/whole.html?check&state=hotfixReady", full},
		{"panel, behind a dial", "components/whole.html?check&state=busy&at=dials/wait", full},
		{"forced colors, landings", "components/whole.html?check&forced&state=busy&at=dials/wait", full},
		{"forced colors, checks", "components/whole.html?check&forced&state=busy&at=dials/checks", wide},
		{"forced colors, tests", "components/whole.html?check&forced&state=busy&at=tests&open=" + shaky, wide},
		{"forced colors, gauges", "components/whole.html?check&forced&state=busy&at=landing", wide},
		{"search keys, phone", "components/whole.html?check&keys&state=busy&person=ann&hosted", phone},
		{"search keys, narrow window", "components/whole.html?check&keys&state=busy&person=ann&hosted", size{900, 800}},
		{"search keys, before the field", "components/whole.html?check&keys&state=busy&person=ann&hosted", size{1399, 900}},
		{"panel, pressing", "components/whole.html?check&press&state=busy", full},
		{"panel, wide desktop", "components/whole.html?check&press&state=busy", size{1920, 1080}},
		{"a very wide screen, dark", "components/whole.html?check&state=busy&away&theme=dark", size{2560, 1300}},
		{"work waits long, phone", "components/whole.html?check&state=slow", phone},
		{"what a commit has passed", "components/whole.html?check&press&state=proven&at=commits/@0", wide},
		{"what a commit has passed, dark phone", "components/whole.html?check&state=proven&theme=dark&at=stages/fast", phone},
		{"what a commit has passed, opened", "components/whole.html?check&state=proven&unfold=checks+fast&at=commits/@0", full},
		{"many stages at one commit", "components/whole.html?check&press&state=manyStages", full},
		{"many stages at one commit, dark phone", "components/whole.html?check&state=manyStages&theme=dark", phone},
		{"all of them, phone", "components/whole.html?check&state=manyStages&open=labels", phone},
		{"nothing lands", "components/whole.html?check&state=outage", wide},
		{"nothing lands, phone", "components/whole.html?check&state=outage", phone},
		{"busy, phone", "components/whole.html?check&state=busy", phone},
		{"trib watch is away, phone", "components/whole.html?check&state=silent", phone},
		{"no answer about some work", "components/whole.html?check&state=unanswered", wide},
		{"away during a slowdown, narrow phone", "components/whole.html?check&press&state=slow&away", size{320, 844}},
		{"outage, narrow phone", "components/whole.html?check&state=outage", size{320, 844}},
		{"watch is away, narrow phone", "components/whole.html?check&state=silent", size{320, 844}},
		{"slow and back after a while, phone", "components/whole.html?check&state=slow&away", phone},
		{"landing together", "components/whole.html?check&state=landing&at=landing", full},
		{"landing together, a stack is open, dark phone", "components/whole.html?check&state=landing&at=landing&theme=dark&open=pack+search/index", phone},
		{"landing, slower than usual, phone", "components/whole.html?check&state=landingSlow&at=landing", phone},
		{"landing, a check failed", "components/whole.html?check&state=landingFailed&at=landing", wide},
		{"broken", "components/whole.html?check&state=broken", wide},
		{"broken, phone", "components/whole.html?check&state=broken", phone},
		{"quarantine", "components/whole.html?check&state=quarantine", wide},
		{"hotfix is ready", "components/whole.html?check&state=hotfixReady", wide},
		{"hotfix is ready, phone", "components/whole.html?check&state=hotfixReady", phone},
		{"by session", "components/whole.html?check&state=busy&by=session", wide},
		{"by session, dark phone", "components/whole.html?check&state=busy&theme=dark&at=groups&by=session", phone},
		{"lanes by folder, phone", "components/whole.html?check&state=busy&by=folder", phone},
		{"100 sessions", "components/whole.html?check&state=manySessions&by=session", wide},
		{"100 sessions, dark phone", "components/whole.html?check&state=manySessions&by=session&theme=dark", phone},
		{"lanes by person", "components/whole.html?check&state=batches&by=author", wide},
		{"pressing", "components/whole.html?check&press&state=busy", wide},
		{"pressing, phone", "components/whole.html?check&press&state=busy", phone},
		{"behind a dial, phone", "components/whole.html?check&state=busy&at=dials/wait", phone},
		{"many workers", "components/whole.html?check&state=manyWorkers&at=landing", full},
		{"all workers, dark phone", "components/whole.html?check&state=manyWorkers&theme=dark&at=workers", phone},
		{"one worker", "components/whole.html?check&state=fourWorkers&at=workers/checks-7d9f8b6c5-d6861", full},
		{"one worker that is gone, dark phone", "components/whole.html?check&state=fourWorkers&theme=dark&at=workers/worker-old", phone},
		{"pressing workers", "components/whole.html?check&press&state=fourWorkers", full},
		{"a few workers, dark phone", "components/whole.html?check&state=fourWorkers&theme=dark&at=landing", phone},
		{"behind a dial, dark", "components/whole.html?check&state=busy&theme=dark&at=dials/checks", wide},
		{"releases", "components/whole.html?check&state=busy&at=releases/production", wide},
		{"code", "components/whole.html?check&state=busy&code=@8", wide},
		{"code, dark phone", "components/whole.html?check&state=busy&theme=dark&code=@8", phone},
		{"tests", "components/whole.html?check&state=busy&at=tests&open=" + shaky, wide},
		{"tests, dark phone", "components/whole.html?check&state=busy&theme=dark&at=tests&open=" + shaky, phone},
		{"releases, dark phone", "components/whole.html?check&state=busy&theme=dark&at=releases/production", phone},
		{"rolling back", "components/whole.html?check&state=healthy&at=rollback/production", wide},
		{"rolling back, dark phone", "components/whole.html?check&state=healthy&theme=dark&at=rollback/production", phone},
		{"review of going back, phone", "components/whole.html?check&state=busy&at=promote/production/@6", phone},
		{"after an absence", "components/whole.html?check&press&state=busy&away", wide},
		{"after an absence, phone", "components/whole.html?check&press&state=busy&away", phone},
		{"what somebody missed", "components/whole.html?check&state=busy&away&at=away", wide},
		{"what somebody missed, dark phone", "components/whole.html?check&state=broken&away&theme=dark&at=away", phone},
		{"trib host", "host/page/components/projects.html?check", wide},
		{"trib host, dark", "host/page/components/projects.html?check&theme=dark", wide},
		{"trib host, phone", "host/page/components/projects.html?check", phone},
		{"trib host, busy", "host/page/components/projects.html?check&state=busy", wide},
		{"trib host, busy phone", "host/page/components/projects.html?check&state=busy", phone},
		{"trib host, tablet", "host/page/components/projects.html?check&state=busy", size{768, 900}},
		{"trib host, narrow desktop", "host/page/components/projects.html?check&state=broken&theme=dark", size{900, 900}},
		{"trib host, quiet dark phone", "host/page/components/projects.html?check&state=quiet&theme=dark", phone},
	}

	// A file in journeys is what one kind of person comes to the page for.
	journeys, err := filepath.Glob("../web/components/journeys/*.js")
	if err != nil || len(journeys) == 0 {
		t.Fatalf("found no journeys: %v", err)
	}
	for _, file := range journeys {
		name := strings.TrimSuffix(filepath.Base(file), ".js")
		path := "components/whole.html?check&journey=" + name
		if strings.HasPrefix(name, "host-") {
			path = "host/page/components/projects.html?check&journey=" + name
		}
		looks = append(looks, look{"journey, " + name, path, full}, look{"journey, " + name + ", phone", path, phone})
	}

	// Some pages take many more frames than others. Give the next one to whichever
	// browser finishes first. Separate browsers keep both tabs in the foreground
	// and prevent the pages from changing each other's local storage.
	pages := make(chan look, len(looks))
	for _, page := range looks {
		pages <- page
	}
	close(pages)
	var stuck, slow atomic.Bool // the others would wait just as long, for the same reason
	check := func(b *browser, page look) {
		t.Run(page.name, func(t *testing.T) {
			if strings.Contains(page.path, "&forced&") {
				media := func(value string) {
					features := []map[string]string{{"name": "forced-colors", "value": value}}
					if err := b.call(b.tab, "Emulation.setEmulatedMedia", map[string]any{"features": features}, nil); err != nil {
						t.Fatal(err)
					}
				}
				media("active")
				defer media("none")
			}
			faults, err := b.faults(srv.URL+"/"+page.path, page.size.width, page.size.height)
			if _, ok := errors.AsType[*tooSlow](err); ok {
				slow.Store(true)
			}
			cannotTell(t, err)
			if err != nil {
				stuck.Store(true)
				t.Fatal(err)
			}
			if strings.Contains(page.path, "&keys&") {
				checkSearchKeys(t, b)
			}
			for i, f := range faults {
				if i == 10 {
					t.Errorf("and %d more", len(faults)-i)
					break
				}
				t.Error(f)
			}
		})
	}

	var group sync.WaitGroup
	for _, b := range []*browser{open(t, path), open(t, path)} {
		group.Go(func() {
			for page := range pages {
				if stuck.Load() || slow.Load() {
					return
				}
				check(b, page)
			}
		})
	}
	group.Wait()
	if stuck.Load() {
		t.Fatal("left out the rest, because a page can’t be opened")
	}
}

// ownFont returns styles with fonts from testdata in place of the machine's. Words are as
// wide as the font makes them, so without this the test finds something on one machine and
// nothing on another. This font is wider than most, so what fits here fits elsewhere.
func ownFont(t *testing.T, file string) []byte {
	styles, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	own := bytes.ReplaceAll(styles, []byte(" system-ui, sans-serif"), []byte(" check"))
	own = bytes.ReplaceAll(own, []byte(" ui-monospace, monospace"), []byte(" check-code"))
	if bytes.Contains(own, []byte("system-ui")) || bytes.Contains(own, []byte("monospace")) {
		t.Fatalf("%s names its fonts in another way than this test knows, so it can't put its own there", file)
	}
	if bytes.Equal(own, styles) {
		return styles
	}
	return append(own, `
@font-face { font-family: check; font-weight: 100 500; src: url(/fonts/DejaVuSans.woff2); }
@font-face { font-family: check; font-weight: 600 900; src: url(/fonts/DejaVuSans-Bold.woff2); }
@font-face { font-family: check-code; font-weight: 100 900; src: url(/fonts/DejaVuSansMono.woff2); }
`...)
}

func findBrowser(t *testing.T) string {
	want := os.Getenv(browserVariable)
	if want == "" {
		t.Skipf("needs %s, see mise run test:page", browserVariable)
	}
	if want != "find" {
		return want
	}
	// Workers have the headless shell, and the budgets are for it. A full browser
	// keeps nearly twice as much memory for the same page.
	if path, err := exec.LookPath("chromium-headless-shell"); err == nil {
		return path
	}
	if path := playwrightShell(); path != "" {
		return path
	}
	for _, name := range []string{"chromium", "google-chrome", "chrome",
		"/opt/pw-browsers/chromium", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Fatalf("found no Chromium or Chrome. Install one, run playwright install chromium, or name it in %s", browserVariable)
	return ""
}

// Playwright installs a headless shell per revision outside PATH. Prefer
// the newest executable one, even while another revision is installing.
func playwrightShell() string {
	root := os.Getenv("PLAYWRIGHT_BROWSERS_PATH")
	if root == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		root = filepath.Join(cache, "ms-playwright")
	}
	if !filepath.IsAbs(root) {
		return ""
	}
	var newest int
	var shell string
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		n, ok := strings.CutPrefix(entry.Name(), "chromium_headless_shell-")
		if !ok {
			continue
		}
		revision, err := strconv.Atoi(n)
		if err != nil || revision <= newest {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		for _, file := range []string{
			"chrome-headless-shell-linux64/chrome-headless-shell",
			"chrome-headless-shell-mac-arm64/chrome-headless-shell",
			"chrome-headless-shell-mac-x64/chrome-headless-shell",
			"chrome-linux/headless_shell",
		} {
			if path, err := exec.LookPath(filepath.Join(dir, file)); err == nil {
				shell, newest = path, revision
				break
			}
		}
	}
	return shell
}

func TestPlaywrightShell(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", root)
	install := func(revision string, mode os.FileMode) string {
		dir := filepath.Join(root, "chromium_headless_shell-"+revision, "chrome-headless-shell-linux64")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "chrome-headless-shell")
		if err := os.WriteFile(path, nil, mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	install("1001", 0o644)
	if got := playwrightShell(); got != "" {
		t.Fatalf("selected an incomplete install: %s", got)
	}
	install("999", 0o755)
	want := install("1000", 0o755)
	if got := playwrightShell(); got != want {
		t.Fatalf("selected %q, want %q", got, want)
	}
}
