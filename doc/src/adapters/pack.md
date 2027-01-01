# Packs

Install `trib-pack-go` or `trib-pack-node` on the worker’s PATH. Test an installed adapter with
`trib adapter check pack go`. An empty plan means the adapter has nothing to share for this command.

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

Choose only disposable files the tool validates. Exclude credentials, test results and logs.
Supply up to four distinct variable names ending in `CACHE`. Never use a `TRIB_` variable.
