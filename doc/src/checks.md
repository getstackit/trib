# Checks and evidence

## Previewing a change

Before editing, name files or directories from the repository root to find out which first-stage checks they affect, which
paths need approval and who else changed the same files. Include new files by name.

```sh
trib impact web shared/new.go
```

After staging, run `trib impact` without paths to check your branch commits and staged changes for conflicts.
Review dependent branches and their worktrees before rewriting. Rewritten pull requests need fresh approval.
Git alone can miss dependencies on previous tips.

Changed inputs or worker platforms can invalidate passes. Times sum individual check durations and exclude worker waits.

If another request could lose a pass, consider letting it land first. Two edits can merge cleanly and still change inputs
to the same check. The preview compares each request separately with and without your edit, using up to 16 requests
with evidence and about two seconds. Conflicts and changes to `trib.yaml` can prevent a comparison.

Use `-ref` to choose another target, `-local` to stay offline or `-json` for tools.

### Reviewing check inputs

Use `trib impact -graph` to compare the files checks get with their dependencies. Look for missing inputs and edits
outside the graph. [Choose a driver](graph.md) to use your build system or the Go adapter.
Advice never changes which checks run or which passes count.

## Checking only what a change affects

Without `files`, every change to a tracked file reruns a check. Say what it needs, and a pass counts for as long as those
files are the same:

```yaml
checks:
  web:
    run: cd web && npm test
    files: [web, shared, package.json]
  api:
    run: make -C api test
    files: ["api/**", shared, "!api/docs"]
  links: ./check-links
```

If one branch changes `web` and another `api`, both passes still count once they are merged. Only `links`, which sees
everything, runs again.

Patterns are paths from the top of the repository. A directory stands for all that is in it, `*` stays within one directory
and `**` doesn't. `!` leaves files out, and wins. A list with only those, such as `["!docs"]`, is a safe start, because new
files are included by themselves.

**If you forget a file,** a change to it could break the check unnoticed. So the check gets a checkout with only its files
and no history, and normally fails the first time, on your machine. The [hourly check from nothing](#what-stays-between-runs)
gives every check all files, to catch those that don't mind a missing one. If that finds something, `trib status` names the
commit, and trib ignores the check's `files` until you change them.

### Files that never need a build

```yaml
ignore: ["*.md", docs]
```

A change to only these files runs nothing and needs no deployment: a newer commit counts as passed in an environment if
nothing else changed. A check that does need some, such as one for links, lists them in its own `files`, and those win.
Leave out whatever ends up in what you build. `!` doesn't work here.

If your cloud deploys every commit, tell it separately. On Railway, list what should deploy as watch paths. Patterns with
`!` also skipped commits that changed code when we tried them.

## Evidence

```
Trib-Evidence: test 7bd2433c05623deae98a919d9a4a217b 3.2s linux/amd64 612MB
```

A commit has one such line for each check that passed. The key is a hash of the check's files, its command and its
[parameters](setup.md#checks-with-parameters), so it survives rewording, squashing and rebasing. It doesn't cover the
machine or its tools.

Evidence isn't signed. Whoever can push can claim a pass, see
[SECURITY.md](https://github.com/getstackit/trib/blob/main/SECURITY.md). To keep strangers from doing that in a pull
request, trib only believes evidence in work that it landed itself. What you push to main or merge on GitHub is checked
again. If only people you trust can get something into main, turn that off:

```yaml
evidence: anyone
```

### Where a check passed

A pass on a Mac doesn't count for a check that lands on Linux workers. If the platform can't matter, say so:

```yaml
checks:
  format:
    run: test -z "$(gofmt -l .)"
    anywhere: true
```

`trib evidence -stats` shows how often a check ran again only for this.

### Checks that failed first

`failed=2` in the evidence says that the check failed twice before it passed on the same files. It counts as a pass, but
the check may not be reliable. `trib times` lists which ones do this most, the page's inbox has those that did it three times
in a week, and the [hook](hooks.md) `flaky` can tell you.

### Evidence that was wrong

A check can pass when it shouldn't, for example thanks to files from an earlier run. If it then fails
[from nothing](#what-stays-between-runs), even when tried again, that evidence stops counting everywhere until the check
passes from nothing. `trib explain` has the output, and the hook `disproved` can tell you.

The commit keeps its confidence tags and can still be promoted, so look at `trib status` first.

### Where landing could reuse more evidence

`trib evidence -stats` shows for the last 100 landings which checks ran again and why:

| Reason | What to do |
| --- | --- |
| **Missing** | Nobody had run it on that work. Use `trib commit` |
| **Main**, **batch** | Something landed or was tested with it that changed its files. Narrow its [`files`](#checking-only-what-a-change-affects) |
| **Elsewhere** | It passed on another platform. Set [`anywhere`](#where-a-check-passed) if that can't matter |

It also names checks that ran though the files they mostly run for hadn't changed. To see what leaving files out would save
at most, before you do it:

```sh
trib evidence -stats -without 'web/*.css' -without 'web/*.js'
```

Use `-n 200` or `-since 24h` for another range, and `-json` for tools.

### Trying a check on the predicted merge

This is an experiment. If a check often runs again because of what landed in the meantime, `trib commit` can also run it on
the merge that it expects:

```sh
git config --local trib.predict static-analysis
trib commit -shadow -m "Update the catalog"
```

**Only do this where you trust everyone who can push,** since it runs their queued code on your machine. The check needs
`anywhere: true`, no steps, and a pass in under 30 seconds. It never fails the commit.

`-shadow` alone, or `TRIB_SHADOW=1`, runs nothing extra and only records what the prediction would have been.
`trib evidence -stats` then says how often it was right.

### Showing the evidence to other tools

`trib evidence env/production` lists each check that a commit had to pass, and what says that it did. `-in-toto` prints
[in-toto](https://in-toto.io) [test results](https://github.com/in-toto/attestation/blob/main/spec/predicates/test-result.md),
one per line. They aren't signed, and a check without evidence has none. With [cosign](https://docs.sigstore.dev):

```sh
trib evidence -in-toto env/production > evidence.jsonl
head -n 1 evidence.jsonl > statement.json
cosign attest-blob --key cosign.key --statement statement.json --bundle statement.bundle
cosign verify-blob-attestation --key cosign.pub --bundle statement.bundle \
  --type https://in-toto.io/attestation/test-result/v0.1 \
  --digestAlg gitCommit --digest "$(git rev-parse env/production^{commit})"
```

The statements have the commands from trib.yaml in them, and by default cosign writes each signature to a public log.

## What stays between runs

A check's checkout stays for its next run, with whatever git ignores: `node_modules`, `target`, compiled output. On a Go
project with 80 packages, checking a change to one takes 0.4s instead of 9.4s. A check that starts with `npm ci` throws that
away.

Old files can mislead a check, so

- a check that fails runs again from nothing, and that answer counts
- `trib watch` checks the newest verified commit from nothing once an hour. If that fails, `trib status` says so, and the
  check always runs from nothing until it passes. Without a clear answer, trib runs that check again later. Change how
  often with `-clean-every`

Add `-clean` to `trib commit`, `trib run` or `trib watch` to start from nothing yourself. The files are in `trib` in your
user cache directory, usually `~/.cache`. You can delete them while no check is running.

## Sharing build outputs

[Packs](adapters/pack.md) work automatically with [Depot](railway.md#run-a-depot). For scripts that share outputs explicitly,
list `TRIB_DEPOT` and other required variables in `env`.
Keep the tests outside the build command so they always run.

```yaml
checks:
  unit:
    env: [TRIB_DEPOT]
    run: |
      trib depot build -out dist -key "node-$(node -v)" -- npm run build &&
      npm test
```

Choose an absent output path. Only regular files and directories can be shared.
Use the same command and output path in each check. Workers match the project, checked-out Git tree,
OS, architecture, command and key. Include tool versions, target, build settings and any other inputs
outside Git in the key. Only share reproducible builds without secrets. Checks that share inputs
can supply one another's builds, so use this only among trusted contributors.

HTTP workers wait up to 90 seconds for an identical build in progress. If the builder stops reporting,
another worker can take over within 30 seconds. Filesystem workers may build in parallel.

Without Depot or on a clean run, the command builds locally. So do checks with secrets.
To stop reuse, unset `TRIB_DEPOT` on the workers.

## Checks that hang

In the first stage, `trib watch` stops checks after three times their median duration or 15 minutes, whichever is longer.
It needs three successful landing runs per check, or failing that, three successful stage runs. Local commits don't count.

Set `limit` to apply a timeout everywhere.

```yaml
checks:
  test:
    run: go test ./...
    limit: 20m
```

On timeout, trib sends `QUIT` to get Go and Java thread dumps, then kills the check after 5 seconds.
[GitHub Actions](monitoring.md#running-checks-on-github-actions) checks get at least 30 minutes.

## Checks that couldn't tell

If a check can't give an answer, because a database is down for example, have it exit with status 75. That never counts as a
failure of the work:

```yaml
checks:
  integration: |
    pg_isready -q -t 10 || { echo "the test database is down"; exit 75; }
    go test ./integration/...
```

People see the last lines that it prints as the reason. `make` always exits with 2, so call the check without it.

`trib commit` tries twice more and then exits with status 2. In the queue, the work is set aside after three tries, others
go first, and trib tries it again by itself. It is only handed back if the check keeps saying this about it while passing
for other work.

trib also sets work aside if a check can't even start three times, for example because the machine can't write a file.

## What a check gets from your shell

Checks run with the environment of whoever starts them, so one can pass for you and fail elsewhere. Name the variables that
it needs, and it gets no others besides the usual ones, such as `PATH`, `HOME` and proxies:

```yaml
checks:
  store:
    run: go test ./internal/store
    env: [TEST_DATABASE_URL]
```

Evidence covers the names and not the values. If a value affects the result, make it a [parameter](setup.md#checks-with-parameters):

```yaml
checks:
  calendar:
    run: go test ./calendar
    files: [calendar, go.mod, go.sum]
    env: []
    with: {GOTOOLCHAIN: go1.27.5, TZ: UTC}
```

**Credentials** go in `secrets`, never in `with`, which is public:

```yaml
checks:
  fetch:
    run: ops/test-download
    env: []
    secrets: [READ_TOKEN]
```

Whoever runs the machine has to allow it in [TRIB_SECRETS_FILE](release-script.md#limit-access-on-a-machine). This gives
`fetch` the value of `TRIB_SECRET_DOWNLOAD`, only in the stage `soak`:

<!-- not tested: operator policy, outside trib.yaml -->
```yaml
- {name: READ_TOKEN, env: DOWNLOAD, checks: [fetch], stage: soak}
```

Anyone who can change code that the check runs can use the credential, in the first stage even before the work lands. So use
read-only ones. trib masks the value in the output, but not if it is encoded. A new value doesn't rerun the check. Such a
check can't have `tests`.

If Go tests are slow every time, see whether something gives each of your shells another `PATH`. Go runs a test again if a
variable that it read has changed.

## Settings that an older trib doesn't know

`trib watch` refuses a `trib.yaml` with a setting that it doesn't know, and hands back work that adds one. Update it first,
or say that it can go without the setting until then:

```yaml
optional: [ignore]

ignore: ["*.md"]
```

- For a setting of a check, stage, adapter or hook, write `checks.files`, `stages.notice`, `adapters.stacks` or `hooks.broken`.
- `trib status` says which of these the watcher knows by now, so that you can take them out again.
- Settings that hold work back, such as `approval` and `adapters.forge`, can't be optional.
- This is for new settings, not for new values of a known one.
