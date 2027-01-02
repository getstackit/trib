# Install and configure

New to TRIB? Start with [your first verified commit](quickstart.md). To move an existing project over
step by step, see [adopting TRIB](adopt.md).

## Install the CLI

Use Linux or macOS with Git 2.38 or newer. Homebrew has the stable CLI with all its adapters:

```sh
brew install getstackit/tap/trib
```

These docs follow `main`, so a release can lack something described here. To get what's on `main`, use Go:

```sh
go install github.com/getstackit/trib@main
```

For Claude Code or Codex, run `trib agent install` for your account.
If you [stack branches with Stackit](stackit.md), install [both skills](agents.md#from-an-agent) instead.

```sh
trib agent install
stackit agent install
```

## Configure your project

Run `trib init` in a terminal. Choose [Try it myself](adopt.md#try-checks-on-your-own) for private checks or
**Set up this project** to create a `trib.yaml` for review. To [join a running TRIB](add-project.md), use `trib init -shared`.

1. Use the arrows to browse detected checks. Press `v` for the full command, Space to select it or `e` to edit it.
   Choose **Add a check** to enter your own command.
2. Choose whether to check on `git commit`. For a project you can also add the [skill for coding agents](agents.md#from-an-agent)
   or prepare a [watcher repository](cli/services.md#trib-watch). Start the watcher separately.
3. Review the changes. **Finish and run checks** tests staged files with the proposed settings without changing what you
   staged. If a check fails, retry or edit the command. Your settings are saved either way.

With a combined Host and Worker, [try your draft on the connected worker](railway.md#check-a-github-repository)
before committing it. Include only commands that can run with the files already on `main`.

Run `trib init` again to edit checks or inspect the setup. If TRIB can't preserve a custom configuration exactly, it
offers a read-only preview. Edit that file directly.

You can also write `trib.yaml` yourself:

```yaml
checks:
  vet: go vet ./...
  test: go test ./...

stages:
  - name: fast
    checks: [vet, test]
```

When importing GitHub Actions, review which steps share a checkout. `trib init` groups a build with later browser
tests in the same job and directory, and groups tasks such as `frontend:build` and `frontend:test:property` by
their shared prefix. Check that the worker has the browser and system packages the job installs.

Each check gets its own checkout of the staged files, without your unstaged edits or your `node_modules`. Have it install
what it needs. What it builds [stays for its next run](checks.md#what-stays-between-runs).

```sh
git add trib.yaml
trib commit -m "Check changes with TRIB"
git log -1 --format=%B
```

The commit has a `Trib-Evidence` line for each check that passed. Get it onto `main` the way you usually do.

`trib doctor` checks the setup without running anything: hooks, mise, whether your forge would refuse what trib lands,
and how long the checks take.

## Turn on the merge queue

Run this in a clone that may push to `main`, and leave it running. The remote has to be called `origin` and support
atomic pushes. From your development checkout, [add `-managed`](cli/services.md#trib-watch) for a separate watcher repository.

```sh
trib watch -land
```

**Before you do that on a shared repository,** read [who TRIB trusts](https://github.com/getstackit/trib/blob/main/SECURITY.md)
and [how to isolate checks](monitoring.md#watching-from-a-server). Anyone who can push can claim that a check passed, and
checks run code from branches in the queue. The watcher also
[deletes branches](landing.md#branches-that-landed) an hour after they landed.

Then hand over a change from your own clone:

```sh
git switch -c update-catalog
# Edit the catalog and stage the change with git add.
trib commit -m "Update the catalog"
trib land
```

`trib land` returns once the work is queued. `trib status` and [the dashboard](monitoring.md) show how it goes. See
[landing work](landing.md#landing-work) for the rest.

## Projects using mise

A check can name a [mise](https://mise.jdx.dev) task with `mise` in place of `run`:

```yaml
checks:
  check-go:
    mise: check:go
  check-web:
    mise: ["web:install", "check:web"]
stages:
  - name: fast
    checks: [check-go, check-web]
```

A list runs in order in one checkout. Checks run at the same time, each in its own checkout, so keep tasks together
if one needs what the other generates. For arguments, use `run`.

`trib init` can draft that from tasks you name. It doesn't check that they exist.

| Command | What it drafts |
| --- | --- |
| `trib init -mise check` | One check |
| `trib init -mise check:go -mise web:install,check:web` | The two checks above |
| `trib init -split-mise check` | A check for each task that `check` depends on, if it does nothing else and they are in the same file |
| `trib init -shared` | Checks for [a TRIB that already runs](add-project.md), whose workers have none of your tools |

In a [mise monorepo](https://mise.jdx.dev/tasks/monorepo.html), name the project that has the task, or `//:lint` for one at
the top. Patterns such as `//...:test` don't work here.

```yaml
checks:
  web:
    mise: //apps/web:test
    files: [apps/web, libs/schema]
```

- With `files`, the check also gets mise's configuration, lockfiles, task folders and version files, so upgrading a tool
  reruns it. If its tasks all name a project, that goes for those projects and the folders above them. List whatever
  else the tasks read, such as scripts elsewhere, `.env` files, or a `go.mod` that mise takes a version from.
- Commit a `mise.lock`. A version such as `latest` or `26` can differ between machines, and evidence can't tell.
- Every machine that runs checks needs mise. trib trusts the checkout's mise configuration when it runs a check, so
  review that as code.

## Running checks

| Command | What it does |
| --- | --- |
| `trib commit -m "..."` | Runs what hasn't passed on the staged files, and commits with the evidence |
| `trib check page` | Runs only `page` on the staged files. `trib commit` then reuses that pass |
| `git commit`, then `trib land` | Sends passes that `trib check` got in this clone with the request |

A check that you run by hand, outside trib, counts for nothing.

`trib commit` returns at the first failure while the other checks go on. Run it again to see how they did. `-wait 90s`
also returns after that time, and the same command goes on waiting. Staging something else or Ctrl-C stops the checks.

All trib commands on a machine share four places for checks. Change that with `TRIB_LOCAL_JOBS`, the same in all your shells.
A check needs 10 GB or a tenth of the disk free, whichever is less, before it starts.

## Failures that aren't yours

`trib commit` runs a failed check again from nothing, and if that passes, [it counts](checks.md#checks-that-failed-first).
If not, trib runs it on the commit below, without your change:

```
  FAIL  test         run 3.01s, setup 29ms, queue 0s
        it fails without your change too, on 0fd8ddb7
nothing was committed, but your change isn't why test failed. Mend that first, or commit with
git commit, and trib land has the checks run again elsewhere
```

If it passes there, trib tries your change up to twice more before it says that you are to blame. You see the first failure
at once. Run the same command again for the answer.

Without [test reports](#naming-the-tests-that-failed) trib compares whole checks, so a test that failed before can hide one
that you broke.

## Naming the tests that failed

Have your test tool write a JUnit report, and trib names the tests that failed and shows only their output:

```yaml
checks:
  test:
    run: go tool gotestsum --junitfile junit.xml ./...
    tests: junit.xml
```

| Tool | How |
| --- | --- |
| Go | [gotestsum](https://github.com/gotestyourself/gotestsum), as above |
| pytest | `--junitxml=junit.xml` |
| Vitest | `--reporter=junit --outputFile=junit.xml` |
| node | `--test-reporter=junit --test-reporter-destination=junit.xml` |
| Jest | the package jest-junit |

The path is from the top of the repository and can be a pattern such as `reports/*.xml`. Have git ignore the reports.
The exit status still decides whether the check passed.

`trib tests`, and **Tests** on the page, then show which tests need a look over the last 14 days:

```
$ trib tests
774 tests in 5 checks, last seen 4m10s ago
in 14 days 7 of 412 runs failed on files that also passed, which took 23m5s

fail at random, those that waste the most first
  TestCheckout  test  4 of 412 runs, which took 14m20s, last 1h35m0s ago on linux/amd64 for cart/total
      cart_test.go:41: timed out waiting for the total

got slower
  TestSearch  test  9.1s lately, 3.2s before

never run
  TestPrinter  test  skipped: needs a printer
```

A test fails at random if it failed and then passed on the same files. Only runs of the watcher and its workers count,
not those of `trib commit`.

## What retries cost

`trib tests -retries` shows how often a second try helped and how much time that took, over at most 14 days. It also lists
work that was handed back and later landed unchanged, which may have been handed back for nothing.

The tries of `trib commit` are logged in `.git/trib/retries`, with output that can be private. You can delete that.

## Muting a test that fails at random

Until somebody mends it, you can have a test's failures not count for a week:

```
$ trib tests mute TestCheckout -why "waits for a real clock, mended in cart/clock"
muting TestCheckout in test until Sat 2 Jan 14:20; it still runs, and trib tests shows how it does
$ trib tests unmute TestCheckout
```

- The watcher must have seen the test fail and then pass on the same files.
- Anyone who can push can do this, agents too. On the page, whoever may [promote](stages.md#promoting) can.
- The check still fails if another test does, or if a known test is missing from the report.
- After the week, files that only passed because of it are checked again. Mute it again for another week.
- If the command also runs a linter, and that fails together with a muted test, nobody notices. Give it a check of its own.

[![The Tests page: two muted tests, three that fail at random, one that got slower and two that never run](assets/demos/tests.png)](assets/demos/tests.png)

## Checks that test something new each time

If a fuzzer takes its seed from the clock, a second try tests something else and says nothing about the first. Use
`TRIB_BEGAN`, which stays the same for all tries, and until a failure is fixed:

```yaml
checks:
  fuzz: ./fuzz --seed "$(printf %.13s "${TRIB_BEGAN:-$(date -u +%Y-%m-%dT%H)}")"
```

It looks like `2026-12-27T01:57:58Z`. Restarting the watcher starts a new one.

## Checks with parameters

One check can be a quick look in one stage and a thorough one in another:

```yaml
checks:
  soak:
    run: ./soak --for "$budget"
    with: {budget: 5m}
  test: ./run-tests
stages:
  - name: fast
    checks: [test, { soak: { budget: 30s } }]
  - name: soak
    checks: [soak]
```

`with` lists all parameters with their usual values, and the command gets them as environment variables. A pass with `30s`
never counts for `5m`, nor the other way round.

## Checks in containers

A check that needs its own software can be a target in a Dockerfile:

```yaml
checks:
  test: docker build --target test .
```

```dockerfile
FROM golang:1.27.5@sha256:... AS tools
RUN apt-get update && apt-get install -y --no-install-recommends postgresql
WORKDIR /src

FROM tools AS test
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build go test ./...
```

- `trib doctor` says if the image can change without trib noticing, or if every commit looks like a change to Docker.
- If the check has `files`, include the Dockerfile and `.dockerignore`.
- Docker repeats an earlier pass for the same files, even when trib [checks from nothing](checks.md#what-stays-between-runs).
  `--no-cache-filter test` prevents that, but makes each run slower.
- Whoever may use Docker on a machine is as good as root there, and so are the checks.

A [worker](monitoring.md#running-checks-on-other-machines) that is itself a container, as on Railway, usually can't start others.
It can use BuildKit on another machine:

```dockerfile
FROM ghcr.io/getstackit/trib-worker:latest
COPY --from=moby/buildkit:v0.35.2 /usr/bin/buildctl /usr/local/bin/
ENV BUILDKIT_HOST=tcp://buildkit.example.org:1234 TRIB_ENV=BUILDKIT_HOST
```

```yaml
checks:
  test: >
    buildctl build --frontend dockerfile.v0 --local context=. --local dockerfile=.
    --opt target=test
```

Anyone who reaches that address can run what they like there. Give it
[TLS certificates](https://github.com/moby/buildkit#expose-buildkit-as-a-tcp-service) or keep it on a private network.
