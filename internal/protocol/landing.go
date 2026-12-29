package protocol

import (
	"strconv"
	"strings"
)

// LandingChecks reads the watcher build and count of fresh checks from one
// Trib-Landed value. The first word is a branch, even when it contains '='.
// An empty build means the pair is missing or ambiguous.
func LandingChecks(fields []string) (build string, count int) {
	found := false
	for i, field := range fields {
		if i == 0 {
			continue
		}
		key, value, _ := strings.Cut(field, "=")
		switch key {
		case "trib":
			if build != "" || value == "" {
				return "", 0
			}
			build = value
		case "checked":
			n, err := strconv.Atoi(value)
			if found || err != nil || n < 0 {
				return "", 0
			}
			count, found = n, true
		}
	}
	if !found || build == "" {
		return "", 0
	}
	return build, count
}
