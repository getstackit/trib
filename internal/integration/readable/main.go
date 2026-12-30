// Command readable says whether this version of trib can read the trib.yaml on main of other
// repositories. One watcher serves several projects, and a version that can't read a project's
// file stops all of its work.
//
//	go run ./internal/integration/readable https://github.com/example/shop.git
package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/getstackit/trib/internal/config"
)

// unknown tells trib to ask again later, which it wouldn't after a failure. The other
// project can be mended without a new version of trib.
const unknown = 75

func main() {
	dir, err := os.MkdirTemp("", "readable")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(unknown)
	}
	failed := false
	for _, url := range os.Args[1:] {
		if err := read(dir, url); err != nil {
			fmt.Printf("Waiting until this version can read %s: %v\n", url, err)
			failed = true
		}
	}
	_ = os.RemoveAll(dir)
	if failed {
		os.Exit(unknown)
	}
}

func read(dir, url string) error {
	if err := exec.Command("git", "init", "-q", dir).Run(); err != nil {
		return err
	}
	if out, err := exec.Command("git", "-C", dir, "fetch", "-q", "--depth=1", url, "main").CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	show := exec.Command("git", "-C", dir, "show", "FETCH_HEAD:"+config.File)
	show.Stderr = os.Stderr
	file, err := show.Output()
	if err != nil {
		return err
	}
	_, err = config.Parse(file)
	return err
}
