# On-demand workers

A check with `runs_on: github` runs with `trib-exec-github` instead of on a worker. To set that up, see
[Running checks on GitHub Actions](../monitoring.md#running-checks-on-github-actions).

```json
{"version": 1, "ask": "exec", "remote": "origin", "target": "main", "kind": "check", "stage": "fast", "check": "integration",
 "commit": "5db743e8…", "ref": "refs/trib/builds/1798560000-k3v9x2ab", "command": "go test ./integration/...",
 "began": "2026-12-29T17:00:00Z", "fresh": false, "limit": 1800, "within": 2700}
```

```json
{"passed": true, "on": "linux/amd64", "queue": 7, "setup": 13, "seconds": 62}
```

- **Run `command`** with `sh -c` at the top of a checkout of `commit`, with `began` in `TRIB_BEGAN`. The commit is on no branch, and `ref` leads
  to it on the remote until you answer. If `fresh` is true, use nothing that earlier runs left.
- **Keep running until there is an answer,** for up to `within` seconds. What you print to standard error is the check's output.
- **On SIGTERM,** stop what you started within 15 seconds, and exit.
- **Only say `"passed": false` if the command itself failed,** because that counts against the work. Add `"late": true` if you stopped it after
  `limit` seconds of running, or `"untold": true` if it exited with status 75, which
  [says that it can't tell](../checks.md#checks-that-couldnt-tell). For anything else, exit with another status than 0.
- **`on`** is the [platform](../checks.md#where-a-check-passed) of the machine. Without it, the pass counts everywhere.
- **`queue`, `setup` and `seconds`** are how long it took until there was a machine, until the command started, and to run it.
- **For a step,** `kind` is `step`, and `check` has its name. Start it exactly once. If you can't tell how it went, fail, and a person looks
  before it runs again.
- **`secrets`** lists the names of credentials that the job needs. Check that the job may have them before you supply them there, and
  keep them out of the logs.
