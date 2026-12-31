# Dependency graphs

Install your team's driver as `trib-graph-team` on your `PATH`. Try it against a file you plan to change, then
again after staging. Use `-json` to see all paths.

```sh
trib adapter check graph team
trib impact -graph-driver team web/style.css
trib impact -graph-driver team -json
```

To make that driver the default for `trib impact -graph`, put this in `trib.yaml`. Keep `adapters.graph` in
`optional` while older versions of trib still read the project.

```yaml
adapters:
  graph: team
optional: [adapters.graph]
```

The target branch picks the driver. There is no implicit driver. Use `-graph-driver` to override it for one preview, including when trying a
new setting on a branch. Only install drivers you trust. They run locally with your permissions.
If the driver fails, the preview shows the error and keeps the regular check results.

## Writing a driver

Follow the [adapter contract and example](adapters/graph.md). Any language works. In Go, use `adapter.Graph`.
Keep your graph in whatever form your build system uses. Return the files each check depends on, including
transitive dependencies.

- Read the requested Git `tree` from the repository root, for example with `git ls-tree -r` and `git show`.
  The working directory can contain unrelated edits. Leave it and the index alone.
- With `planned` true, the tree is the target before the edits. Account for new paths in `files`.
  Otherwise the tree includes branch commits and staged changes, and `files` can include deletions.
- Match first-stage checks by `name` or `run`. Treat commands and repository contents as untrusted data. Never execute them.
- Return one entry per check you understand. Give exact repository-relative paths in `files` with forward slashes.
  To explain why you cannot analyze one check, give a `problem` instead. Omit unsupported checks.
- Set `covers_changes` only if you considered every changed path for this check. Otherwise trib can still
  point out missing inputs, but won't suggest narrowing the check for this edit.
- Optionally give root labels in `packages` and suggested [file patterns](checks.md#checking-only-what-a-change-affects)
  in `source_patterns`. Keep configuration, fixtures and other runtime inputs when reviewing these suggestions.

## Go driver

The release archive includes `trib-graph-go`. If you installed just the CLI, run
`go install github.com/getstackit/trib/adapters/trib-graph-go@main`.
Try `trib impact -graph-driver go`, then set `graph: go` under `adapters` to use it with `-graph` as before.

In a repository with one Go module at the root, run `trib impact -graph lib/parser_test.go` before narrowing
`files`. Look for checks that pick up a change outside their imports, and for sources that their checkout omits.
Run `trib impact -graph` again after staging to include new imports.

Simple commands such as `go test ./api/...` need no setup. For scripts, flags or mise tasks, commit a `trib.go.json` at
the repository root listing the packages each check tests. Use `!` to omit packages from testing. Their imported code still counts.

```json
{"unit": ["./...", "!./integration/..."], "integration": ["./integration/..."]}
```

Use `-json` for the full lists of missing files, edits outside imports and suggested Go source patterns.
Review these patterns whenever you add packages. They include all build tags and platforms. Keep module files, scripts,
embedded assets, generated inputs and anything tests read at runtime. Imports alone can't tell you what a script reads.

## Returning file dependencies

When the request has `"supports_nodes": true`, you can give a check's starting files and the edges to their inputs.
For older clients, include every dependency in the check's `files` or report a problem.

```json
{
  "checks": [{"name": "web", "files": ["src/client.ts"]}],
  "nodes": [
    {"path": "src/client.ts", "depends_on": ["generated/user.ts"]},
    {"path": "generated/user.ts", "depends_on": ["schema/user.proto"]}
  ]
}
```

Use exact file paths from the repository root for both ends of each edge. List each node once.
A path without a node needs no further inputs. Here the check needs all three files.
Look in `transitive` under `graph.checks` in the JSON preview for additional files reached through edges.

## Combining drivers

A repository with several languages can use one driver that understands the whole build or combine several.
Try them together with `trib impact -graph-driver go,web,schema schema/user.proto`.
Upgrade clients and watchers that only accept a single name before committing a list.

```yaml
adapters:
  graph: [go, web, schema]
```

Install all three programs on each machine that previews the graph. Here `web` and `schema` are examples of
drivers supplied by the team. Each gets the same request. They can run at the same time.

The Go and web drivers can report checks that use `generated/user.go` and `generated/user.ts` respectively.
The schema driver can connect both to their source, without naming either check.

```json
{
  "checks": [],
  "nodes": [
    {"path": "generated/user.go", "depends_on": ["schema/user.proto"]},
    {"path": "generated/user.ts", "depends_on": ["schema/user.proto"]}
  ]
}
```

Dependencies from different drivers add up, even for the same path or check. If a driver fails, use the remaining
results to find missing inputs. Only expect suggestions about edits outside a check when every driver reports
that check with `covers_changes` true. Drivers that only supply edges leave that question open.
Use a single driver to see its suggested patterns. Combining exclusions could hide another driver's inputs.
