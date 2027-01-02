package engine

import "slices"

const requestOrder = "request-order"

// Capabilities that clients look for in a watcher's report.
const (
	goesOn           = "branches-go-on" // pushing more commits leaves the earlier ones in line
	pausing          = "pauses"
	muting           = "mutes"
	announcementRefs = "announcement-refs"
	// RequestEvidence means the watcher can reuse evidence from a landing request.
	RequestEvidence = "request-evidence"
	requestScopes   = "request-scopes"
)

func capabilities(lands, predict bool) []string {
	// Even without landing, requests can wait in line.
	names := []string{"progressive-stacks", goesOn}
	if !lands {
		return names
	}
	names = append(names, "hotfixes", "combined-stacks", "priorities", pausing, muting, announcementRefs, RequestEvidence, requestScopes, requestOrder)
	if predict {
		names = append(names, "predict-checks")
	}
	return names
}

// Supports reports whether the watcher advertised a capability.
func (w Worker) Supports(name string) bool {
	return slices.Contains(w.Capabilities, name)
}
