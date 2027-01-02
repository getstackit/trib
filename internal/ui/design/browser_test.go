package design

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// browser talks to Chromium in its own protocol over a pair of pipes, one message after the
// other. https://chromedevtools.github.io/devtools-protocol lists what it understands.
type browser struct {
	in   *os.File
	out  *bufio.Reader
	last int
	tab  string
	// trouble is what went wrong in the tab with the page that is open now.
	trouble []string
	// limit ends a browser that hangs.
	limit *time.Timer
}

// patience is how long one page may go without getting further.
const patience = time.Minute

// grace is how long it may still take once a script in it failed.
const grace = 3 * time.Second

// mostSlow is how many times slower than usual a machine may be before what fails on it says
// nothing about the page.
const mostSlow = 10

// tooSlow is the error of a page that failed on a machine slower than that.
type tooSlow struct {
	times float64
	said  string
}

func (e *tooSlow) Error() string {
	return fmt.Sprintf("this machine is %g times slower than usual, so this says nothing about the page: %s", e.times, e.said)
}

// unsure counts the pages that failed only because the machine is too slow.
var unsure atomic.Int32

// TestMain leaves a file where TRIB_UNSURE says if nothing failed but the machine was too slow
// to tell. go test can't pass on an exit status of our own.
func TestMain(m *testing.M) {
	code := m.Run()
	if n := unsure.Load(); code == 0 && n > 0 {
		fmt.Printf("couldn't tell about %d pages, because this machine is too slow\n", n)
		if file := os.Getenv("TRIB_UNSURE"); file != "" {
			if err := os.WriteFile(file, nil, 0o600); err != nil {
				fmt.Println(err)
			}
		}
		code = 1
	}
	os.Exit(code)
}

// cannotTell skips a test if the error is that the machine is too slow.
func cannotTell(t *testing.T, err error) {
	t.Helper()
	if _, ok := errors.AsType[*tooSlow](err); ok {
		unsure.Add(1)
		t.Skip(err)
	}
}

// slower asks the page how much slower than usual this machine is.
func (b *browser) slower() (float64, error) {
	script, err := os.ReadFile("../web/components/speed.js")
	if err != nil {
		return 0, err
	}
	var said struct {
		Result struct{ Value float64 }
	}
	err = b.call(b.tab, "Runtime.evaluate", map[string]any{"expression": strings.Replace(string(script), "export ", "", 1) + "\nslower()"}, &said)
	return max(1, said.Result.Value), err
}

func open(t *testing.T, path string) *browser {
	t.Helper()
	theirIn, in, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out, theirOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var said bytes.Buffer
	// It has no sandbox because checks run in a container, and it only opens our own page.
	cmd := exec.Command(path, "--headless", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage", "--no-first-run", "--hide-scrollbars",
		// Keep renderer memory down while two browsers measure pages at once.
		"--enable-low-end-device-mode",
		// Headless Chromium can report no hover device. Give the worker squares a mouse.
		"--blink-settings=primaryHoverType=2,availableHoverTypes=2",
		"--disable-background-networking", "--user-data-dir="+t.TempDir(), "--remote-debugging-pipe")
	cmd.ExtraFiles = []*os.File{theirIn, theirOut} // it expects them as 3 and 4
	cmd.Stderr, cmd.WaitDelay = &said, time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	theirIn.Close()
	theirOut.Close()
	// One that hangs ends the pipe, and so whatever waits for an answer. That counts from the last
	// page, since all of them together can take minutes on a busy machine.
	limit := time.AfterFunc(patience, func() { cmd.Process.Kill() })
	t.Cleanup(func() {
		limit.Stop()
		in.Close()
		cmd.Process.Kill()
		cmd.Wait()
		out.Close()
		if t.Failed() {
			t.Logf("%s said:\n%s", path, said.Bytes())
		}
	})
	b := &browser{in: in, out: bufio.NewReader(out), limit: limit}
	if err := b.openTab(); err != nil {
		t.Fatal(err)
	}
	return b
}

// call asks for something in a tab, or of the browser itself without one, and puts the answer
// in result.
func (b *browser) call(tab, method string, params map[string]any, result any) error {
	b.last++
	ask, err := json.Marshal(struct {
		ID      int            `json:"id"`
		Session string         `json:"sessionId,omitempty"`
		Method  string         `json:"method"`
		Params  map[string]any `json:"params,omitempty"`
	}{b.last, tab, method, params})
	if err != nil {
		return err
	}
	if _, err := b.in.Write(append(ask, 0)); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	for {
		text, err := b.out.ReadBytes(0)
		if err != nil {
			return fmt.Errorf("%s: the browser is gone: %w", method, err)
		}
		var reply struct {
			event
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(text[:len(text)-1], &reply); err != nil {
			return err
		}
		switch {
		case reply.ID != b.last: // something that happened
			if what := reply.trouble(); what != "" {
				b.trouble = append(b.trouble, what)
			}
			continue
		case reply.Error != nil:
			return fmt.Errorf("%s: %s", method, reply.Error.Message)
		case result == nil:
			return nil
		}
		return json.Unmarshal(reply.Result, result)
	}
}

// event is something that happened in a tab, without anybody asking for it.
type event struct {
	Method string `json:"method"`
	Params struct {
		Exception struct {
			Text      string `json:"text"`
			URL       string `json:"url"`
			Line      int    `json:"lineNumber"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
		Entry struct {
			Source string `json:"source"`
			Level  string `json:"level"`
			Text   string `json:"text"`
			URL    string `json:"url"`
		} `json:"entry"`
	} `json:"params"`
}

// trouble says what is wrong if a script failed or isn't there, and nothing for other events.
func (e event) trouble() string {
	switch x, l := e.Params.Exception, e.Params.Entry; {
	case e.Method == "Runtime.exceptionThrown":
		return fmt.Sprintf("%s:%d: %s", x.URL, x.Line+1, cmp.Or(x.Exception.Description, x.Text))
	case e.Method == "Log.entryAdded" && l.Source == "network" && l.Level == "error" && strings.HasSuffix(l.URL, ".js"):
		return l.URL + ": " + l.Text
	}
	return ""
}

// Reuse one tab so Chromium can keep its renderer between pages.
func (b *browser) openTab() error {
	var target struct {
		ID string `json:"targetId"`
	}
	if err := b.call("", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		return err
	}
	var tab struct {
		ID string `json:"sessionId"`
	}
	if err := b.call("", "Target.attachToTarget", map[string]any{"targetId": target.ID, "flatten": true}, &tab); err != nil {
		return err
	}
	for _, news := range []string{"Runtime.enable", "Log.enable"} {
		if err := b.call(tab.ID, news, nil, nil); err != nil {
			return err
		}
	}
	b.tab = tab.ID
	return nil
}

// Page.navigate can answer while the previous document still has its results on
// screen. Wait for the new document even when two cases open the same URL.
func (b *browser) navigate(url string) error {
	type frame struct {
		Loader string `json:"loaderId"`
	}
	var next struct {
		frame
		Error string `json:"errorText"`
	}
	if err := b.call(b.tab, "Page.navigate", map[string]any{"url": url}, &next); err != nil {
		return err
	}
	if next.Error != "" {
		return fmt.Errorf("opening %s: %s", url, next.Error)
	}
	if next.Loader == "" {
		return fmt.Errorf("no new document for %s", url)
	}
	for {
		var page struct {
			Tree struct {
				Frame frame `json:"frame"`
			} `json:"frameTree"`
		}
		if err := b.call(b.tab, "Page.getFrameTree", nil, &page); err != nil {
			return err
		}
		if page.Tree.Frame.Loader == next.Loader {
			return b.call(b.tab, "Page.resetNavigationHistory", nil, nil)
		}
		time.Sleep(time.Millisecond)
	}
}

// faults opens a page at this size and returns what it says about itself.
func (b *browser) faults(url string, width, height int) ([]string, error) {
	b.limit.Reset(patience)
	b.trouble = nil
	if err := b.call(b.tab, "Emulation.setDeviceMetricsOverride", map[string]any{"width": width, "height": height, "deviceScaleFactor": 1, "mobile": false}, nil); err != nil {
		return nil, err
	}
	if err := b.navigate(url); err != nil {
		return nil, err
	}
	// Without news for this long it is stuck, or longer on a slow machine.
	const still = patience / 2
	since, allowed, times, waiting, reached := time.Now(), still, 1.0, false, ""
	for ; ; time.Sleep(20 * time.Millisecond) {
		if waited := time.Since(since); waited >= allowed {
			if waiting {
				break
			}
			var err error
			if times, err = b.slower(); err != nil {
				return nil, err
			}
			if allowed = time.Duration(float64(still) * min(times, mostSlow)); waited >= allowed {
				break
			}
			b.limit.Reset(allowed - waited + patience)
		}
		var said struct {
			Result struct {
				Value struct {
					Faults  *[]string `json:"faults"`
					Reached string    `json:"reached"`
					Slower  float64   `json:"slower"`
				} `json:"value"`
			} `json:"result"`
		}
		if err := b.call(b.tab, "Runtime.evaluate", map[string]any{"returnByValue": true, "expression": `
			({ slower: +(document.documentElement?.dataset.slower ?? 1), reached: document.documentElement?.dataset.reached ?? "",
				faults: document.documentElement?.dataset.faults == null ? null : [...document.querySelectorAll("#faults li")].map(li => li.textContent) })`}, &said); err != nil {
			return nil, err
		}
		if said.Result.Value.Faults != nil {
			faults := *said.Result.Value.Faults
			if times := said.Result.Value.Slower; len(faults) > 0 && times > mostSlow {
				return nil, &tooSlow{times, strings.Join(faults, "\n")}
			}
			return faults, nil
		}
		// The page with all parts takes over 30 s on a busy worker. It says how far it is, so
		// only one that got stuck runs out of time.
		if now := said.Result.Value.Reached; now != reached && !waiting {
			reached, since, allowed = now, time.Now(), still
			b.limit.Reset(patience)
		}
		// A page whose script can't load never says anything. One that is only broken in part
		// still lists what it found, so it gets a moment for that.
		if len(b.trouble) > 0 && !waiting {
			since, allowed, waiting = time.Now(), grace, true
		}
	}
	why := strings.Join(append([]string{"the page didn’t get to measuring itself"}, b.trouble...), "\n")
	if times > mostSlow {
		return nil, &tooSlow{times, why}
	}
	return nil, errors.New(why)
}

// Synthetic DOM events don't move focus through the browser's tab order. Use the
// browser keyboard and check what would actually receive a click at each stop.
func checkSearchKeys(t *testing.T, b *browser) {
	t.Helper()
	key := func(name string, code, modifiers int) {
		t.Helper()
		for _, kind := range []string{"keyDown", "keyUp"} {
			if err := b.call(b.tab, "Input.dispatchKeyEvent", map[string]any{
				"type": kind, "key": name, "windowsVirtualKeyCode": code, "modifiers": modifiers,
			}, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	focused := func(id string) {
		t.Helper()
		var got struct {
			Result struct{ Value string }
		}
		expr := `(() => {
			const n = document.activeElement, r = n.getBoundingClientRect();
			const top = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2);
			return (n.contains(top) && n.matches(":focus-visible") ? "" : "hidden ") + (n.id || n.tagName);
		})()`
		if err := b.call(b.tab, "Runtime.evaluate", map[string]any{"expression": expr}, &got); err != nil {
			t.Fatal(err)
		}
		if got.Result.Value != id {
			t.Fatalf("keyboard focus on %s, wanted %s", got.Result.Value, id)
		}
	}
	key("/", 191, 0)
	focused("find")
	if err := b.call(b.tab, "Input.insertText", map[string]any{"text": "cart"}, nil); err != nil {
		t.Fatal(err)
	}
	key("Tab", 9, 0)
	focused("end-search")
	key("Tab", 9, 8) // Shift
	focused("find")
	key("Enter", 13, 0)
	focused("H2")
	key("Escape", 27, 0)
	focused("begin-search")
}
