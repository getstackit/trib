// Command release verifies local and published archives and generates the tap formula.
package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 2 && args[0] == "formula":
		if !regexp.MustCompile("^v" + stable + "$").MatchString(args[1]) {
			return fmt.Errorf("expected stable tag, got %q", args[1])
		}
		version := args[1][1:]
		sums, err := checksums(os.Stdin, version)
		if err != nil {
			return err
		}
		fmt.Print(formula(version, sums))
		return nil
	case slices.Equal(args, []string{"check", "--published"}), slices.Equal(args, []string{"check", "--published-version"}):
		dir, err := os.MkdirTemp("", "published-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		version, err := publishedVersion(dir, fetch, git)
		if err != nil {
			return err
		}
		if args[1] == "--published-version" {
			fmt.Println(version)
			return nil
		}
		return published(dir, version, fetch)
	case slices.Equal(args, []string{"check", "--snapshot"}):
		cmd := exec.Command("goreleaser", "release", "--snapshot")
		cmd.Env = append(os.Environ(), "GORELEASER_CURRENT_TAG=v0.0.0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	case slices.Equal(args, []string{"check"}):
	default:
		return errors.New("usage: script/check-release [--snapshot|--published|--published-version] or script/homebrew TAG")
	}
	data, err := os.ReadFile("dist/metadata.json")
	if err != nil {
		return err
	}
	var meta struct{ Commit, Version string }
	if err := json.Unmarshal(data, &meta); err != nil {
		return err
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if meta.Commit != head {
		return errors.New("dist belongs to another commit")
	}
	_, err = verify("dist", meta.Version)
	return err
}

func git(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	return strings.TrimSpace(string(data)), err
}

func fetch(url, path string) error {
	cmd := exec.Command("curl", "-fsSL", "--max-time", "120", "--retry", "3", "-o", path, url)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func publishedVersion(dir string, download func(string, string) error, query func(...string) (string, error)) (string, error) {
	manifest := filepath.Join(dir, "checksums.txt")
	if err := download(repo+"/releases/latest/download/checksums.txt", manifest); err != nil {
		return "", err
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		return "", err
	}
	match := regexp.MustCompile(`  trib-([0-9]+\.[0-9]+\.[0-9]+)-`).FindSubmatch(data)
	if match == nil {
		return "", errors.New("latest release has no stable version")
	}
	version := string(match[1])
	tag := "v" + version
	ref := "refs/tags/" + tag
	refs, err := query("ls-remote", repo+".git", ref, ref+"^{}")
	if err != nil {
		return "", err
	}
	head, err := query("rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	commits := map[string]string{}
	for line := range strings.Lines(refs) {
		f := strings.Fields(line)
		if len(f) == 2 {
			commits[f[1]] = f[0]
		}
	}
	commit, ok := commits[ref+"^{}"]
	if !ok {
		commit = commits[ref]
	}
	if commit == "" || commit != head {
		return "", fmt.Errorf("%s does not point at the promoted commit", tag)
	}
	return version, nil
}

func published(dir, version string, download func(string, string) error) error {
	tag := "v" + version
	for _, target := range targets {
		name := archive(version, target)
		if err := download(repo+"/releases/download/"+tag+"/"+name, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	expected, err := verify(dir, version)
	if err != nil {
		return err
	}
	tap := filepath.Join(dir, "trib.rb")
	if err := download("https://raw.githubusercontent.com/getstackit/homebrew-tap/main/Formula/trib.rb?tag="+tag, tap); err != nil {
		return err
	}
	actual, err := os.ReadFile(tap)
	if err != nil {
		return err
	}
	if string(actual) != expected {
		return fmt.Errorf("the Homebrew tap does not match %s", tag)
	}
	fmt.Println("Verified the public tap and release for", tag)
	return nil
}

func expectedFiles() ([]string, error) {
	entries, err := os.ReadDir("adapters")
	if err != nil {
		return nil, err
	}
	files := []string{"LICENSE", "trib"}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "trib-") {
			files = append(files, e.Name())
		}
	}
	return files, nil
}

func verify(dir, version string) (string, error) {
	f, err := os.Open(filepath.Join(dir, "checksums.txt"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	sums, err := checksums(f, version)
	if err != nil {
		return "", err
	}
	files, err := expectedFiles()
	if err != nil {
		return "", err
	}
	result := formula(version, sums)
	for name, sum := range sums {
		if err := verifyArchive(filepath.Join(dir, name), sum, files); err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		stableVersion, _, _ := strings.Cut(version, "-SNAPSHOT-")
		if !strings.Contains(result, fmt.Sprintf("/%s\"\n      sha256 %q", strings.Replace(name, version, stableVersion, 1), sum)) {
			return "", fmt.Errorf("formula does not match %s", name)
		}
		fmt.Println("Verified", name)
	}
	return result, nil
}

func verifyArchive(path, sum string, files []string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != sum {
		return errors.New("incorrect SHA256")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer z.Close()
	tr := tar.NewReader(z)
	var names []string
	for {
		item, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if item.Typeflag != tar.TypeReg || item.Size == 0 || item.Name != "LICENSE" && item.Mode&0111 == 0 {
			return fmt.Errorf("invalid file %s", item.Name)
		}
		names = append(names, item.Name)
	}
	if _, err := io.Copy(io.Discard, z); err != nil {
		return err
	}
	slices.Sort(names)
	if !slices.Equal(names, files) {
		return fmt.Errorf("unexpected files: %v", names)
	}
	return nil
}
