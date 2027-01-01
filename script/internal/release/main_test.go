package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return data
}

func build(t *testing.T, version, omit string) string {
	t.Helper()
	dir := t.TempDir()
	files, err := expectedFiles()
	must(t, err)
	var sums strings.Builder
	for _, target := range targets {
		name := archive(version, target)
		f, err := os.Create(filepath.Join(dir, name))
		must(t, err)
		h := sha256.New()
		z := gzip.NewWriter(io.MultiWriter(f, h))
		w := tar.NewWriter(z)
		for _, file := range files {
			if file == omit {
				continue
			}
			must(t, w.WriteHeader(&tar.Header{Name: file, Size: int64(len(target)), Mode: 0755}))
			_, err = w.Write([]byte(target))
			must(t, err)
		}
		must(t, w.Close())
		must(t, z.Close())
		must(t, f.Close())
		fmt.Fprintf(&sums, "%x  %s\n", h.Sum(nil), name)
	}
	must(t, os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(sums.String()), 0600))
	return dir
}

func fixture(t *testing.T) {
	t.Chdir(t.TempDir())
	must(t, os.MkdirAll("adapters/trib-secrets-github", 0755))
}
func TestRelease(t *testing.T) {
	t.Chdir("../../..")
	if regexp.MustCompile("(?m)^changelog:").Match(read(t, ".goreleaser.yaml")) {
		t.Fatal("changelog can suppress --release-notes")
	}
	fixture(t)
	for _, version := range []string{"1.2.3", "1.2.3-SNAPSHOT-abcdef"} {
		dir := build(t, version, "")
		result, err := verify(dir, version)
		must(t, err)
		if strings.Contains(result, "SNAPSHOT") || strings.Count(result, "releases/download/v1.2.3/") != 4 {
			t.Fatal(result)
		}
	}
	const version = "1.2.3"
	dir := build(t, version, "trib-secrets-github")
	if _, err := verify(dir, version); err == nil || !strings.Contains(err.Error(), "unexpected files") {
		t.Fatal(err)
	}
	dir = build(t, version, "")
	must(t, os.WriteFile(filepath.Join(dir, archive(version, targets[0])), []byte("changed"), 0600))
	if _, err := verify(dir, version); err == nil || !strings.Contains(err.Error(), "incorrect SHA256") {
		t.Fatal(err)
	}
	sums := string(read(t, filepath.Join(dir, "checksums.txt")))
	first, _, _ := strings.Cut(sums, "\n")
	for _, invalid := range []string{first, sums + first, strings.Replace(sums, "trib-", "../trib-", 1)} {
		if _, err := checksums(strings.NewReader(invalid), version); err == nil {
			t.Fatal("accepted", invalid)
		}
	}
}

func TestPublished(t *testing.T) {
	fixture(t)
	dir := build(t, "1.2.3", "")
	tap, err := verify(dir, "1.2.3")
	must(t, err)
	fetch := func(_ string, path string) error {
		name := filepath.Base(path)
		if name == "trib.rb" {
			return os.WriteFile(path, []byte(tap), 0600)
		}
		return os.WriteFile(path, read(t, filepath.Join(dir, name)), 0600)
	}
	head := "another"
	git := func(args ...string) (string, error) {
		if args[0] == "ls-remote" {
			return "object\trefs/tags/v1.2.3\ncommit\trefs/tags/v1.2.3^{}\n", nil
		}
		return head, nil
	}
	if _, err := publishedVersion(t.TempDir(), fetch, git); err == nil || !strings.Contains(err.Error(), "promoted commit") {
		t.Fatal(err)
	}
	head = "commit"
	tmp := t.TempDir()
	version, err := publishedVersion(tmp, fetch, git)
	must(t, err)
	if version != "1.2.3" {
		t.Fatal(version)
	}
	must(t, published(tmp, version, fetch))
	tap = "out of date"
	if err := published(tmp, version, fetch); err == nil || !strings.Contains(err.Error(), "Homebrew tap") {
		t.Fatal(err)
	}
}
