package ui

// Dashboard paths shared by the HTTP router and the browser. Regenerate
// web/names.js with go generate ./internal/ui after changing these.
var Places = map[string]string{
	"depot": "depot", "main": "history", "events": "events", "groups": "groups", "away": "away",
	"environments": "releases", "workers": "workers", "tests": "tests", "quarantine": "quarantine",
}

// A name follows these paths. Promotion takes a stage and optionally a commit.
var Kinds = map[string]string{
	"stage": "stages", "commit": "commits", "run": "runs", "dial": "dials", "worker": "workers",
	"output": "output", "releases": "releases", "rollback": "rollback", "promote": "promote",
}

var FormerPlaces = map[string]string{"environments": "environments", "needs": "events"}
