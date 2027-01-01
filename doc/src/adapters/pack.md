# Packs

Install `trib-pack-go` or `trib-pack-node` on the worker’s PATH. Test an installed adapter with
`trib adapter check pack go`. An empty plan means the adapter has nothing to share for this command.

When [Depot is connected](../railway.md#run-a-depot), workers automatically try the installed Go and Node packs.
The Go pack shares public module downloads on cold workers for direct `go test`, `go build`, `go list` and `go vet`
commands with `go.mod` and a nonempty `go.sum`. It leaves warm module caches, vendored projects and private proxies alone.
For a direct pure Go build such as `go build -trimpath ./...`, the Go pack also shares compiler entries
when `CGO_ENABLED=0` and the default build cache does not yet exist. This also works without a `go.sum`. It leaves custom build caches,
compiler helpers, experimental settings and compound commands alone. It never shares Go test results.

The Node pack uses the compile cache for Node 22.8 or newer with `package.json` and a direct
`node`, `npm`, `pnpm` or `yarn` command. Each command still runs.

The Go and Node packs keep a private cache in each checkout across commits. The tool validates entries
against the new source on every run. A warm checkout skips both transfers. A replacement worker can
start with the last snapshot published for the check and publish a new one after success. A watcher
restart can lose track of the previous snapshot.

When a worker needs a snapshot, it downloads a manifest and fetches the file groups missing from its
local cache. Reserve up to 256 MiB per worker account for compressed groups in addition to the
checkouts. A worker publishing an update sends the manifest and changed files. It occasionally
repackages the snapshot to limit requests and space taken by deleted files. A missing group makes
the worker rebuild. No other check can supply these groups.

Set `packs` to restrict or extend the list. A check’s list replaces the project list.
Use `depot: false` to run without Depot.

```yaml
packs: [go, node]
checks:
  unit:
    packs: [go]
    run: go test ./...
  plain:
    depot: false
    run: npm test
```

Workers leave existing cache variables alone. Clean runs, checks with secrets or steps and local checks
skip packs. A missing pack or unavailable Depot falls back to the original command. Use
[explicit build outputs](../checks.md#sharing-build-outputs) for custom scripts.

## Writing a pack

Read one request on stdin in the check’s checkout. Inspect the manifests and installed tools.
Never execute the supplied command.

```json
{"version":1,"ask":"plan","run":"go test ./..."}
```

Print one answer on stdout. Use `{"caches":[]}` to decline. For each cache give the environment
variable that locates the tool’s directory, a relative path inside it to share and a key including
the format and tool version. Use `.` to share the entire directory.

```json
{"caches":[{"env":"GOMODCACHE","path":"cache/download","key":"modules-v1-go1.27.5"}]}
```

Set `"incremental": true` on a cache only when the tool can discard stale entries after inputs change or
disappear. Include every compatibility requirement the tool cannot check in `key`. Leave the field out
to restrict reuse to the same input tree. Never mark a final build output or test result as incremental.

Choose only disposable files the tool validates. Exclude credentials, test results and logs.
Supply up to four distinct variable names ending in `CACHE`. Never use a `TRIB_` variable.
