package depot

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const Address = "TRIB_DEPOT"
const Token = "TRIB_DEPOT_TOKEN"

// Access scopes every output to the exact input tree supplied to this check.
// The worker keeps the signing password. Only a temporary grant leaves it.
func Access(address, secret, scope string) (string, string) {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", ""
	}
	switch u.Scheme {
	case "file":
		if u.Host == "" && filepath.IsAbs(u.Path) {
			return address, fmt.Sprintf("%x", sha256.Sum256([]byte(scope)))
		}
	case "https", "http":
		if len(secret) >= 20 && u.Host != "" {
			return address, Grant(secret, scope, time.Now().Add(time.Hour))
		}
	}
	return "", ""
}

type Store interface {
	Get(context.Context, string) (io.ReadCloser, error)
	Put(context.Context, string, *os.File) error
}

type directory string

func (d directory) Get(_ context.Context, key string) (io.ReadCloser, error) {
	return os.Open(filepath.Join(string(d), key))
}
func (d directory) Put(_ context.Context, key string, f *os.File) error {
	dir := string(d)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".upload-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, f)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Link(tmp.Name(), filepath.Join(dir, key))
}

type remote struct{ base, grant, builder string }

var errBuilding = errors.New("another worker may be building")

var transport = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (r remote) request(ctx context.Context, method, key string, body io.Reader) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(r.base, "/")+"/v1/"+key, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.grant)
	if r.builder != "" && method != http.MethodPut {
		req.Header.Set(builderHeader, r.builder)
	}
	res, err := transport.Do(req)
	if err != nil {
		return nil, err
	}
	observe(ctx, res)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		res.Body.Close()
		if res.StatusCode == http.StatusNotFound && res.Header.Get("Retry-After") == "1" {
			return nil, errBuilding
		}
		if res.StatusCode == http.StatusNotFound {
			return nil, os.ErrNotExist
		}
		return nil, errors.New(res.Status)
	}
	return res.Body, nil
}

func (r remote) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	until := time.Now().Add(buildWindow)
	for {
		body, err := r.request(ctx, http.MethodGet, key, nil)
		if !errors.Is(err, errBuilding) || time.Until(until) < time.Second {
			return body, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// Keep the hint alive through compilation and upload. A failed renewal
// only permits duplicate work. It must never fail or delay the build.
func (r remote) keepAlive(ctx context.Context, key string) {
	tick := time.NewTicker(buildLease / 3)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			body, err := r.request(ctx, http.MethodHead, key, nil)
			if err != nil {
				return
			}
			body.Close()
		}
	}
}

func (r remote) Put(ctx context.Context, key string, f *os.File) error {
	body, err := r.request(ctx, http.MethodPut, key, io.LimitReader(f, maxObject))
	if err != nil {
		return err
	}
	return body.Close()
}

func Open(address, grant string) Store {
	u, err := url.Parse(address)
	if err != nil {
		return nil
	}
	if u.Scheme == "file" && u.Host == "" && filepath.IsAbs(u.Path) && validID(grant) {
		return directory(filepath.Join(u.Path, grant))
	}
	if (u.Scheme == "https" || u.Scheme == "http") && grant != "" {
		return remote{base: address, grant: grant}
	}
	return nil
}

// Build only reuses an output when the destination is absent. A failed
// transfer never replaces an existing file or changes a build's result.
func Build(ctx context.Context, store Store, toolchain, out string, args []string, build func() error) error {
	return BuildFor(ctx, store, "", toolchain, out, args, build)
}

func BuildFor(ctx context.Context, store Store, packName, toolchain, out string, args []string, build func() error) error {
	if store == nil {
		return build()
	}
	a := Activity{Pack: packName, Result: "fallback", Reason: "existing"}
	defer func() { a.report() }()
	parent := ctx
	ctx = context.WithValue(ctx, activityKey{}, &a)
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return build()
	}
	h := sha256.New()
	for _, part := range append([]string{"v1", runtime.GOOS, runtime.GOARCH, toolchain, out}, args...) {
		fmt.Fprintf(h, "%d:%s", len(part), part)
	}
	key := hex.EncodeToString(h.Sum(nil))
	if r, ok := store.(remote); ok {
		r.builder = rand.Text()
		store = r
	}
	start := time.Now()
	body, err := store.Get(ctx, key)
	switch {
	case err == nil:
		err = unpack(body, out, key, &a)
		body.Close()
		a.Lookup = time.Since(start).Milliseconds()
		if err == nil {
			a.Result, a.Reason = "hit", ""
			slog.Info("Depot restored build", "elapsed_ms", a.Lookup)
			return nil
		}
		a.Reason = "invalid"
	case errors.Is(err, os.ErrNotExist):
		a.Result, a.Reason = "miss", "cold"
		if r, ok := store.(remote); ok {
			// Renewal requests must not update the foreground activity.
			renew, cancel := context.WithTimeout(parent, buildWindow)
			defer cancel()
			go r.keepAlive(renew, key)
		}
	case errors.Is(err, errBuilding):
		a.Result, a.Reason = "miss", "busy"
	default:
		a.Reason = "unavailable"
	}
	a.Lookup = time.Since(start).Milliseconds()
	if err := ctx.Err(); err != nil {
		return err
	}
	start = time.Now()
	err = build()
	a.Build = time.Since(start).Milliseconds()
	if err != nil {
		a.Reason = "build"
		return err
	}
	if a.Reason == "invalid" || a.Reason == "unavailable" {
		return nil
	}
	start = time.Now()
	defer func() { a.Upload = time.Since(start).Milliseconds() }()
	f, err := os.CreateTemp("", "trib-output-")
	if err != nil {
		a.Result, a.Reason = "fallback", "output"
		return nil
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if packTimed(f, out, key, a.Build) != nil {
		a.Result, a.Reason = "fallback", "output"
		return nil
	}
	a.Bytes, err = f.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil || store.Put(ctx, key, f) != nil {
		a.Result, a.Reason = "fallback", "upload"
		return nil
	}
	slog.Info("Depot stored build", "elapsed_ms", time.Since(start).Milliseconds())
	return nil
}
