package engine

import (
	"fmt"
	"slices"
	"strings"

	cfg "github.com/getstackit/trib/internal/config"
)

// SkippedWarning describes settings that the watcher uses but did not recognize.
func (s *Snapshot) SkippedWarning() string {
	missed := cfg.MissedByWatch(s.Skipped)
	if len(missed) == 0 {
		return ""
	}
	return saySkipped("trib watch", missed)
}

// settled returns the optional settings that the watcher has seen and didn't skip.
func (r Repo) settled(config *Config, skipped []string) (known []string, err error) {
	if len(config.Optional) == 0 {
		return nil, nil
	}
	// What is new in trib.yaml may still be ahead of it. It has read what passed.
	_, passed, err := r.tag(config.Stages[0].Tag())
	if err != nil || passed == "" {
		return nil, err
	}
	read, err := r.config(passed)
	if err != nil {
		return nil, nil // an older trib.yaml than this version takes
	}
	for _, name := range config.Optional {
		if slices.Contains(read.Optional, name) && !slices.Contains(skipped, name) {
			known = append(known, name)
		}
	}
	return known, nil
}

// SettledNote says which settings needn't be optional any more.
func (s *Snapshot) SettledNote() string {
	if len(s.Settled) == 0 {
		return ""
	}
	return fmt.Sprintf("trib watch knows %s by now, so take that out of optional in %s, unless somebody else still uses an older trib",
		strings.Join(s.Settled, ", "), cfg.File)
}
