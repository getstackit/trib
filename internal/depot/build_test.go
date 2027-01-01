package depot

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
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
	if err := pack(f, path, "key"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{data[:len(data)-1], append([]byte{0}, data[1:]...)} {
		if restore(bytes.NewReader(bad), path+"-new", "key") == nil {
			t.Fatal("accepted corrupt build")
		}
	}
	if restore(bytes.NewReader(data), path+"-new", "other") == nil {
		t.Fatal("accepted wrong key")
	}
	if err := restore(bytes.NewReader(data), path+"-new", "key"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, path+"-link"); err != nil {
		t.Fatal(err)
	}
	if pack(f, path+"-link", "key") == nil {
		t.Fatal("followed link")
	}
}

func TestBuildFallback(t *testing.T) {
	want := errors.New("command failed")
	for _, s := range []Store{nil, remote{"http://127.0.0.1:1", "no"}, directory(t.TempDir())} {
		if got := Build(context.Background(), s, "key", filepath.Join(t.TempDir(), "file"), nil, func() error { return want }); !errors.Is(got, want) {
			t.Fatal(got)
		}
	}
}
