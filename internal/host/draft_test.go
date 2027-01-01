package host

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Force progress to arrive before the proxy finishes sending the draft.
// The real watcher can win this race while the writer is reading EOF.
func TestDraftProgressWhileWriting(t *testing.T) {
	watcher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		control := http.NewResponseController(w)
		if err := control.EnableFullDuplex(); err != nil {
			t.Error(err)
			return
		}
		io.WriteString(w, "start")
		if err := control.Flush(); err != nil {
			t.Error(err)
			return
		}
		io.Copy(w, r.Body)
	}))
	defer watcher.Close()
	h := Host{running: map[string]*runner{"shop": {work: watcher.Listener.Addr().String()}}}
	mux := http.NewServeMux()
	h.addChanges(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	body, send := io.Pipe()
	defer send.Close()
	// A client blocked reading the pipe needs the writer to close on timeout.
	defer context.AfterFunc(ctx, func() { send.CloseWithError(ctx.Err()) })()
	req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+"/projects/shop/try", body)
	if err != nil {
		t.Fatal(err)
	}
	const draft = "draft=checks"
	req.ContentLength = int64(len(draft))
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if _, err = io.CopyN(io.Discard, res.Body, 5); err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(send, draft); err != nil {
		t.Fatal(err)
	}
	send.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil || string(got) != draft {
		t.Fatalf("response ended with %q: %v", got, err)
	}
}
