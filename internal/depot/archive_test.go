package depot

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type archiveSource struct {
	compressed []byte
	corrupt    bool
}

// Frame the input like a producer so mutations reach the tar reader too.
func (a archiveSource) Get(_ context.Context, key string) (io.ReadCloser, error) {
	sum := sha256.Sum256(append([]byte(key), a.compressed...))
	if a.corrupt {
		sum[0] ^= 1
	}
	return io.NopCloser(io.MultiReader(bytes.NewReader(a.compressed), bytes.NewReader(sum[:]))), nil
}
func (archiveSource) Put(context.Context, string, *os.File) error { panic("published a fallback") }

func FuzzDepotRestore(f *testing.F) {
	for kind := range byte(8) {
		f.Add(kind, []byte("artifact"))
	}
	f.Fuzz(func(t *testing.T, kind byte, data []byte) {
		if len(data) > 8192 {
			return
		}
		kind %= 8
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		check := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		check(tw.WriteHeader(&tar.Header{Name: ".", Typeflag: tar.TypeDir}))
		h := &tar.Header{Name: "payload", Typeflag: tar.TypeReg, Size: int64(len(data))}
		switch kind {
		case 1:
			h.Name = "../outside"
		case 2:
			h.Name = "sub/../../outside"
		case 3, 4:
			h.Typeflag = tar.TypeSymlink
			if kind == 4 {
				h.Typeflag = tar.TypeLink
			}
			h.Linkname = "../outside"
			h.Size = 0
		}
		check(tw.WriteHeader(h))
		if h.Size > 0 {
			_, err := tw.Write(data)
			check(err)
		}
		if kind == 5 {
			check(tw.WriteHeader(&tar.Header{Name: h.Name, Typeflag: tar.TypeReg}))
		}
		check(tw.Close())
		check(gz.Close())
		raw := buf.Bytes()
		if kind == 6 {
			raw = raw[:len(raw)/2]
		}
		out := filepath.Join(t.TempDir(), "result")
		ran := 0
		failed := errors.New("local build failed")
		err := Build(t.Context(), archiveSource{raw, kind == 7}, "tool", out, nil, func() error {
			ran++
			if _, err := os.Lstat(out); !os.IsNotExist(err) {
				t.Fatal("partial output visible to local build")
			}
			return failed
		})
		if kind != 0 {
			if !errors.Is(err, failed) || ran != 1 {
				t.Fatalf("invalid archive %d: %v, builds %d", kind, err, ran)
			}
			return
		}
		check(err)
		got, err := os.ReadFile(filepath.Join(out, "payload"))
		check(err)
		if ran != 0 || !bytes.Equal(got, data) {
			t.Fatalf("wrong restore, builds %d", ran)
		}
	})
}
