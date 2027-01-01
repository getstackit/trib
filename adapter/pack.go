package adapter

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
)

// PackRequest asks an installed adapter about this checkout. Never run Run.
type PackRequest struct {
	Version int    `json:"version"`
	Ask     string `json:"ask"`
	Run     string `json:"run"`
}

// PackCache describes private scratch space for one tool. Only the
// named subtree can move between checks. Tools validate individual entries.
type PackCache struct {
	Env  string `json:"env"`
	Path string `json:"path"`
	Key  string `json:"key"`
	// Incremental means the tool checks entries against its current inputs.
	Incremental bool `json:"incremental,omitempty"`
}

type PackAnswer struct {
	Caches []PackCache `json:"caches"`
}

func (PackAnswer) needs() string { return "caches" }

var cacheVariable = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*CACHE$`)

func (a PackAnswer) check() error {
	if len(a.Caches) > 4 {
		return fmt.Errorf("too many caches")
	}
	seen := map[string]bool{}
	for _, c := range a.Caches {
		if !cacheVariable.MatchString(c.Env) || strings.HasPrefix(c.Env, "TRIB_") || seen[c.Env] {
			return fmt.Errorf("invalid or repeated cache variable %q", c.Env)
		}
		seen[c.Env] = true
		if !fs.ValidPath(c.Path) || strings.ContainsAny(c.Path, "\\\x00") || len(c.Path) > 256 || c.Key == "" || len(c.Key) > 512 {
			return fmt.Errorf("invalid cache path or key for %s", c.Env)
		}
	}
	return nil
}

func Pack(answer func(context.Context, PackRequest) (PackAnswer, error)) {
	run(func(ctx context.Context) error { return serve(ctx, os.Stdin, os.Stdout, "plan", answer) })
}
