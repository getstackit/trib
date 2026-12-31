// Command launcher builds and runs the last passing CLI and adapters together.
// Keep this file self-contained so script/trib can build it without a working module.
package main

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(0)
	if slices.Equal(os.Args[1:], []string{"--trim-go-cache"}) {
		trimIfConfigured()
		return
	}
	if len(os.Args) < 3 {
		log.Fatal("run script/trib or script/trim-go-cache")
	}
	cache, setup, args := os.Args[1], os.Args[2], os.Args[3:]
	dir, err := prepare(filepath.Join(cache, "bin"))
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(exit.ExitCode())
		}
		log.Fatal(err)
	}
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	checks := command == "check" || command == "commit" || command == "run"
	cloud := os.Getenv("CLAUDE_CODE_REMOTE") == "true"
	if cloud {
		if err := setupCloud(setup, cache, command, checks); err != nil {
			log.Printf("script/cloud-setup failed, so checks may lack their tools: %v", err)
		}
	}
	if checks {
		trimIfConfigured()
	}
	os.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	bin := filepath.Join(dir, "trib")
	if cloud && exec.Command("git", "config", "--local", "trib.guarded").Run() != nil {
		// Once per clone so someone can still turn the guard off.
		guard := exec.Command(bin, "guard", "-run", "script/trib", "on")
		guard.Stderr = os.Stderr
		if guard.Run() == nil {
			_ = exec.Command("git", "config", "--local", "trib.guarded", "true").Run()
		}
	}
	log.Fatal(syscall.Exec(bin, append([]string{bin}, args...), os.Environ()))
}

func setupCloud(script, cache, command string, checks bool) error {
	cmd := exec.Command(script)
	if checks {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	// What an agent runs first. The tools are then there by the time that it has a change to check.
	if command != "start" && command != "status" {
		return nil
	}
	f, err := os.Create(filepath.Join(cache, "setup.log"))
	if err != nil {
		return err
	}
	defer f.Close()
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

func prepare(cache string) (string, error) {
	rev, err := exec.Command("git", "rev-parse", "--verify", "--quiet", "refs/tags/confidence/fast^{commit}").Output()
	if err != nil {
		cmd := exec.Command("git", "rev-parse", "--verify", "HEAD^{commit}")
		cmd.Stderr = os.Stderr
		if rev, err = cmd.Output(); err != nil {
			return "", err
		}
	}
	version := strings.TrimSpace(string(rev))
	if err := os.MkdirAll(cache, 0700); err != nil {
		return "", err
	}
	// Worktrees share the lock. Release it before running trib.
	lock, err := os.OpenFile(filepath.Join(cache, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return "", err
	}
	dir := filepath.Join(cache, version)
	if info, err := os.Stat(filepath.Join(dir, "trib")); err != nil || info.Mode()&0111 == 0 {
		if err := build(cache, version); err != nil {
			return "", err
		}
	}
	now := time.Now()
	if err := os.Chtimes(dir, now, now); err != nil {
		return "", err
	}
	hash := regexp.MustCompile("^(?:[0-9a-f]{40}|[0-9a-f]{64})$")
	entries, _ := os.ReadDir(cache)
	for _, e := range entries {
		if e.IsDir() && e.Name() != version && hash.MatchString(e.Name()) {
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > 7*24*time.Hour {
				_ = os.RemoveAll(filepath.Join(cache, e.Name()))
			}
		}
	}
	return dir, nil
}

func build(cache, version string) error {
	tmp, err := os.MkdirTemp(cache, "build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src, out, archive := filepath.Join(tmp, "src"), filepath.Join(tmp, "bin"), filepath.Join(tmp, "src.tar")
	if err := os.Mkdir(src, 0700); err != nil {
		return err
	}
	if err := os.Mkdir(out, 0700); err != nil {
		return err
	}
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return err
	}
	compile := exec.Command("go", "build", "-trimpath", "-o", out, "./apps/trib", "./adapters/...")
	compile.Dir = src
	for _, cmd := range []*exec.Cmd{
		exec.Command("git", "-C", strings.TrimSpace(string(root)), "archive", "-o", archive, version),
		exec.Command("tar", "-xf", archive, "-C", src), compile,
	} {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	return os.Rename(out, filepath.Join(cache, version))
}

func trimIfConfigured() {
	if err := trimCache(); err != nil {
		log.Printf("Could not trim Go build cache: %v", err)
	}
}

func trimCache() error {
	setting, err := exec.Command("git", "config", "--local", "--get", "trib.goCacheGiB").Output()
	if err != nil {
		return nil
	}
	gib, err := strconv.ParseInt(strings.TrimSpace(string(setting)), 10, 33)
	if err != nil || gib <= 0 {
		return err
	}
	path, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		return err
	}
	root := strings.TrimSpace(string(path))
	if !filepath.IsAbs(root) {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(root, "README"))
	if err != nil || !strings.HasPrefix(string(data), "This directory holds cached build artifacts from the Go build system.") {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(root, ".trib-trim"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil
		}
		return err
	}
	now := time.Now()
	var last float64
	if _, err := fmt.Fscan(lock, &last); err == nil && now.Sub(time.Unix(int64(last), 0)) < time.Hour {
		return nil
	}
	if err := trim(root, gib<<30, now.Add(-3*time.Hour)); err != nil {
		return err
	}
	if err := lock.Truncate(0); err != nil {
		return err
	}
	_, err = lock.WriteAt([]byte(strconv.FormatInt(now.Unix(), 10)), 0)
	return err
}

func trim(root string, target int64, cutoff time.Time) error {
	// Go refreshes mtimes at most hourly. Keep recent entries even over budget.
	type artifact struct {
		path string
		info os.FileInfo
	}
	var cold []artifact
	var total int64
	name := regexp.MustCompile("^[0-9a-f]{64}-[ad]$")
	for i := range 256 {
		prefix := fmt.Sprintf("%02x", i)
		bucket := filepath.Join(root, prefix)
		info, err := os.Lstat(bucket)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			continue
		}
		entries, err := os.ReadDir(bucket)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), prefix) || !name.MatchString(e.Name()) {
				continue
			}
			info, err := e.Info()
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				continue
			}
			total += info.Size()
			if info.ModTime().Before(cutoff) {
				cold = append(cold, artifact{filepath.Join(bucket, e.Name()), info})
			}
		}
	}
	slices.SortFunc(cold, func(a, b artifact) int {
		return cmp.Or(a.info.ModTime().Compare(b.info.ModTime()), strings.Compare(a.path, b.path))
	})
	for _, a := range cold {
		if total <= target {
			break
		}
		info, err := os.Lstat(a.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if os.SameFile(info, a.info) && info.ModTime().Equal(a.info.ModTime()) {
			if err := os.Remove(a.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			total -= info.Size()
		}
	}
	return nil
}
