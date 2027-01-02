package depot

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuild(t *testing.T) {
	server := httptest.NewServer(&service{dir: t.TempDir(), secret: password, limit: 2 << 20, slots: make(chan struct{}, 2)})
	defer server.Close()
	for _, endpoint := range []string{server.URL, "file://" + t.TempDir()} {
		t.Run(endpoint, func(t *testing.T) {
			t.Chdir(t.TempDir())
			count := 0
			run := func(scope, key string, want int) {
				t.Helper()
				store := Open(Access(endpoint, password, scope))
				err := Build(t.Context(), store, key, "dist", []string{"build"}, func() error {
					count++
					if err := os.MkdirAll("dist/bin", 0700); err != nil {
						return err
					}
					return os.WriteFile("dist/bin/tool", []byte("binary"), 0755)
				})
				if err != nil || count != want {
					t.Fatalf("%v: builds %d, want %d", err, count, want)
				}
				info, err := os.Stat("dist/bin/tool")
				if err != nil || info.Mode()&0100 == 0 {
					t.Fatalf("mode: %v %v", info, err)
				}
				if data, err := os.ReadFile("dist/bin/tool"); err != nil || string(data) != "binary" {
					t.Fatalf("output: %q %v", data, err)
				}
				if err := os.RemoveAll("dist"); err != nil {
					t.Fatal(err)
				}
			}
			run("one", "v1", 1)
			run("one", "v1", 1)
			run("two", "v1", 2)
			run("one", "v2", 3)
		})
	}
}

func TestCorruptBuildAndSymlink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out")
	if err := os.WriteFile(path, []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(dir, "archive")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := packTimed(f, path, "key", 0); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{data[:len(data)-1], append([]byte{0}, data[1:]...)} {
		if unpack(bytes.NewReader(bad), path+"-new", "key", &Activity{}) == nil {
			t.Fatal("accepted corrupt build")
		}
	}
	if unpack(bytes.NewReader(data), path+"-new", "other", &Activity{}) == nil {
		t.Fatal("accepted wrong key")
	}
	if err := unpack(bytes.NewReader(data), path+"-new", "key", &Activity{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, path+"-link"); err != nil {
		t.Fatal(err)
	}
	if packTimed(f, path+"-link", "key", 0) == nil {
		t.Fatal("followed link")
	}
}

func TestBuildFallback(t *testing.T) {
	want := errors.New("command failed")
	for _, s := range []Store{nil, remote{base: "http://127.0.0.1:1", grant: "no"}, directory(t.TempDir())} {
		if got := Build(context.Background(), s, "key", filepath.Join(t.TempDir(), "file"), nil, func() error { return want }); !errors.Is(got, want) {
			t.Fatal(got)
		}
	}
}

func TestOverlappingBuilds(t *testing.T) {
	s := &service{dir: t.TempDir(), secret: password, limit: 2 << 20, slots: make(chan struct{}, 2)}
	waiting := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.ServeHTTP(w, r)
		if w.Header().Get("Retry-After") != "" {
			select {
			case waiting <- struct{}{}:
			default:
			}
		}
	}))
	defer server.Close()
	store := Open(Access(server.URL, password, "project"))
	key := strings.Repeat("a", 64)
	if _, err := store.Get(t.Context(), key); err == nil || errors.Is(err, errBuilding) {
		t.Fatal("first worker should build")
	}
	peer := make(chan error, 1)
	go func() {
		body, err := store.Get(t.Context(), key)
		if err == nil {
			defer body.Close()
			var data []byte
			data, err = io.ReadAll(body)
			if string(data) != "product" {
				err = errors.New("wrong product")
			}
		}
		peer <- err
	}()
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("no retry hint")
	}
	file, err := os.CreateTemp(t.TempDir(), "build")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteAt([]byte("product"), 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(t.Context(), key, file); err != nil {
		t.Fatal(err)
	}
	if err := <-peer; err != nil {
		t.Fatal(err)
	}
}

func TestAbandonedBuild(t *testing.T) {
	s := new(service)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.buildingElsewhere("one", "first", now) || !s.buildingElsewhere("one", "first", now) || s.buildingElsewhere("other", "second", now) || s.buildingElsewhere("one", "second", now.Add(30*time.Second)) {
		t.Fatal("a miss must delay only simultaneous builds of the same output")
	}
}
