# Install and configure

[Try your first verified commit](quickstart.md) without a remote or a server.
Already have CI? [Adopt TRIB in an existing repository](adopt.md)
with ordinary Git commits, mise tasks and GitHub pull requests.

## Install the CLI

Use Linux or macOS with Git 2.38 or newer. Starting with v0.3.0, Homebrew installs the
stable CLI and all its adapters together.

```sh
brew install getstackit/tap/trib
trib --version
```

Use `brew upgrade trib` for later releases. To follow development with Go, run

```sh
go install github.com/getstackit/trib@main
trib help
```

This installs the version on `main` that these docs follow. Tagged releases can have fewer commands.
Check `trib help` on the machines running the CLI and the watcher before
enabling new features.

## Configure your project

Run `trib init` in your repository. It drafts a `trib.yaml` from the commands
that GitHub Actions runs for changes. If it finds no usable checks, it looks
at mise tasks, package scripts, Go, Cargo, Python, .NET and Make. If the top folder
has no project in one of these languages, it looks for some in the folders below. It reports commands it
skipped and adds the [skill for coding agents](agents.md#from-an-agent) under
`.agents/skills/trib` and `.claude/skills/trib`. It leaves existing files
alone and commits nothing.

Review the draft. If TRIB found no checks, write `trib.yaml` yourself
and run `trib init` again to add the skill.
For example, a Go project can start with two checks in a stage called `fast`.

```yaml
checks:
  vet: go vet ./...
  test: go test ./...

stages:
  - name: fast
    checks: [vet, test]
```

Each check gets its own checkout of the staged files. It can't see unstaged
edits or your local `node_modules`. Have it install what it needs. TRIB can
[keep build output](checks.md#what-stays-between-runs) from that check's own earlier runs.

```sh
git add trib.yaml
# To share the agent skill, also stage both SKILL.md files before committing.
trib commit -m "Check changes with TRIB"
git log -1 --format=%B
```

Look for a `Trib-Evidence` line for each passing check. Get the configuration
onto `main` through your existing workflow before starting the watcher.

## Turn on the merge queue

Use a Git remote named `origin` that supports atomic pushes. In a dedicated
clone with permission to push to `main`, run `trib watch -land`. Leave it
running. Plain `trib watch` follows the stages without merging branches.

**Trust matters.** Anyone who can push can claim a check passed. Checks
execute repository code, including changes submitted to the queue. Read
[who TRIB trusts](https://github.com/getstackit/trib/blob/main/SECURITY.md) and [how to isolate checks](monitoring.md#watching-from-a-server)
before connecting a shared repository. By default the watcher also
[deletes eligible remote branches](landing.md#branches-that-landed) an hour after landing.

From your own clone, start a branch and submit a change.

```sh
git switch -c update-catalog
trib start "Update the catalog"
# Edit the catalog and stage the change with git add.
trib commit -m "Update the catalog"
trib land
```

A successful `trib land` normally means **queued**. Keep working and run
`trib reconcile` when you need the result. Use `trib land -wait 90s` to
wait up to 90 seconds for a landing. If TRIB hands the branch back, run
`trib explain -only update-catalog` for the reason and steps to reproduce it.

Run `trib serve` in a clone and open [the dashboard](http://127.0.0.1:7337/),
or use `trib status` in the terminal. See [landing work](landing.md#landing-work) for
batching, approvals and retries.

## Projects using mise

To preview a project without writing files, use `trib init -dry-run`.
If the project joins a TRIB that already runs, use `trib init -shared`. Its checks then get
their tools from mise, a throwaway Postgres if CI has one, and a memory limit for golangci-lint.
See [Add a project to a running TRIB](add-project.md).
It also suggests how to integrate with pre-commit, Husky, Lefthook, hk or
an existing Git hook. `trib doctor` checks local configuration, mise availability,
hooks and the most recently fetched watcher capabilities without running tasks. It also says
whether the forge would refuse what trib lands, how long the checks take where they run before
landing, and whether the repository's copy of the skill is out of date.

For a `check` task containing only `depends = ["lint", "test"]`, try
`trib init -dry-run -split-mise check`. Omit `-dry-run` to write the draft.
This requires literal dependencies defined in the same top-level mise file.
Each gets its own checkout. Keep tasks together if they share generated files.

If the project already has a task that checks everything, use `trib init -mise check`.
This picks the task directly, even when there are GitHub Actions workflows. It writes
the names you give it without running mise or checking that the tasks exist.

To split the work across workers, repeat `-mise`. For example, a Go project with a
web app and recorded demos can use

```sh
trib init -mise check:go -mise web:install,check:web -mise check:vhs
```

```yaml
checks:
  check-go:
    mise: check:go
  check-web:
    mise: ["web:install", "check:web"]
  check-vhs:
    mise: check:vhs
stages:
  - name: fast
    checks: [check-go, check-web, check-vhs]
```

A list runs in order in one checkout. The web check can use the packages installed
by its first task. If installation fails, the check stops there. Separate checks can
run at the same time, so avoid also running an aggregate task that repeats them.

Use either `mise` or `run` in a check. Use literal task names, with `run` for shell
commands or arguments. The usual `files` and `env` settings apply. Mise can set additional
variables from the checkout.

In a [mise monorepo](https://mise.jdx.dev/tasks/monorepo.html), name the project that has the
task, or use `//:lint` for a task at the top.

```yaml
checks:
  web:
    mise: //apps/web:test
    files: [apps/web, libs/schema]
```

`trib init` drafts one check for each such task that it finds in the projects under
`config_roots`. A pattern such as `//...:test` isn't a task name, so write one check for each
project. That way a change to one of them doesn't rerun the others.

A `mise` check with `files` also gets mise's own configuration, lockfiles and task folders,
and version files such as `.node-version`, wherever they are in the repository. So upgrading
a tool or editing a task reruns it. If all tasks of the check name their project, that only goes
for the files of these projects and of the folders above them. List what else its tasks need, such as scripts in other
folders, `.env` files, or a `go.mod` or `package.json` that mise takes a version from.

A version such as `latest` or `26` can mean another release on each machine, and evidence
doesn't tell them apart. `trib commit` and `trib init` warn about those until you commit the
`mise.lock` that `mise lock` writes.

Install mise on each machine that runs checks. TRIB runs `mise run --force` for each
task so a kept checkout's timestamps cannot skip it. It sets
`MISE_TRUSTED_CONFIG_PATHS` to the checkout for those commands only. Review the
configuration as executable code. Update the watcher and clients before using
`checks.mise` in a shared repository.

## Running checks

Local `trib commit` and `trib run` processes share four check slots across
worktrees and repositories using the same user cache. Set `TRIB_LOCAL_JOBS`
consistently in your shells to change that limit. Each command also respects
`-jobs`, which defaults to its available CPUs. Watchers and hosted workers
have their own limits. Run `trib status` to see busy slots and waiting checks.

Each local check gets its own temporary directory and a default of at most
two CPUs for Go tools. TRIB removes scratch files when the check finishes
and clears leftovers when it reuses a slot. Before starting, it requires
10 GiB free or 10% of the volume, whichever is smaller, on the repository,
user cache and temporary volumes. Checks already running can still use space.

Concurrent commits in the same clone wait for equivalent checks to pass
before taking another slot. If the first check fails or stops, the waiting
commit runs its own check. Use `-clean` to run independently.

`trib commit` stops at the first failure, so that you can start on it, while the other
checks go on by themselves. Run the same command again to see how they did, and whether your
change is [why it failed](setup.md#failures-that-arent-yours). Checks that
passed on the same files in this repository aren't run again. With `-wait 90s` it also stops
waiting after that time, and the same command goes on waiting and then commits. Staging
something else, or Ctrl-C, stops the checks. So does nobody asking for half an hour.

While you are still working on something, `trib check page` runs only the check `page` on
the staged files, and commits nothing. It stops at the first failure, without making sure of it.
`trib commit` doesn't run again what passed there, unless files that the check sees changed
since. A check that you run by hand has to run once more.

You can keep using `git commit`. Run `trib check` on the staged files first, or
only the checks you want to run locally. When you run `trib land` in that clone,
it sends matching cached passes with the request. It doesn't change your commits.
The watcher checks each pass against the actual merge and keeps the ones it uses
in the merge commit. Look for `request-evidence` in `trib status` on the worker.
Older watchers, or a submission from a different clone without the cache, just
run the missing checks. Ordinary `mise run` results aren't in that cache.

## Failures that aren't yours

A check that fails in `trib commit` runs again from nothing. If it passes then, that is a pass,
and the evidence says that it [failed first](checks.md#checks-that-failed-first). If it fails again, trib
runs it on the commit below, without your change:

```
  FAIL  test         run 3.01s, setup 29ms, queue 0s
        it fails without your change too, on 0fd8ddb7
nothing was committed, but your change isn't why test failed. Mend that first, or commit with
git commit, and trib land has the checks run again elsewhere
```

If it passes there, your change may be why, or the check may fail at random. So trib runs it up to
twice more with your change before it says that. One pass is enough: your work is committed, and
the evidence has `failed=2`. Otherwise you read how often it failed:

```
        it failed all 4 times with your change
```

If the check has [test reports](setup.md#naming-the-tests-that-failed), trib compares the tests one by one, and says if
`trib watch` has seen the same test fail at random before.

You see the failure at once, and the rest goes on by itself. Run the same command again for
the answer. It takes no longer if everything passes, and only what failed runs again.

- If your change adds the check or changes its command or files, there is nothing to compare with.
- trib compares the tests that failed if the check [has a report](setup.md#naming-the-tests-that-failed).
  Without one it compares whole checks, so a test that failed before can hide one that your change
  breaks.
- The commit below can be one of yours. trib says so if it isn't on main yet.

## Naming the tests that failed

trib only sees whether a check passes, unless it can read which tests ran. Most test tools can
write that down as a JUnit report. Say where it is:

```yaml
checks:
  test:
    run: go tool gotestsum --junitfile junit.xml ./...
    tests: junit.xml
```

Then trib names the tests that failed when it hands work back, in `trib commit`, `trib explain`,
`trib events` and hooks, and shows what those tests printed instead of the end of all output:

```
handed back: test (TestTotals) failed once merged with main at 5db743e8
```

- The path is from the top of the repository, and can be a pattern such as `reports/*.xml`. Have
  git ignore the reports. trib deletes old ones before each run.
- The exit status still says whether the check passed. If there is no report, or it can't be read,
  trib says so and goes by the output as before.
- Evidence doesn't depend on `tests`, so nothing runs again because you add it.
- pytest has `--junitxml=junit.xml`, Vitest `--reporter=junit --outputFile=junit.xml`, and node
  `--test-reporter=junit --test-reporter-destination=junit.xml`. Go needs
  [gotestsum](https://github.com/gotestyourself/gotestsum), and Jest needs jest-junit.
- An older `trib watch` needs
  [`optional: [checks.tests]`](checks.md#settings-that-an-older-trib-doesnt-know). Workers need the new
  version too.

`trib watch` also remembers each test for 14 days. `trib tests` says which ones need a look, and
so does Tests on the page:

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

- A test fails at random if it failed and then passed on the same files.
- Below it is what it printed when it last failed, at most 12 lines. `trib tests -json` has more.
- Previous failures lists tests missing from the latest passing report for the check. Renaming
  a package can put its former tests here. Their history stays separate from current tests.
- A test got slower if its last few passes took at least half as long again as is usual for it, and
  over a second more. What a busy machine adds to all tests of the check doesn't count.
- The runs are those that `trib watch` and its workers did, not those of `trib commit`. A pass that
  landing takes over from a commit isn't one either.
- This is in the repository, at `refs/trib/tests/<branch>`. It can lag by up to 20 minutes, or by a
  minute after a test failed.

## What retries cost

Run `trib tests -retries` to see how often each retry recovered and how much command time
it added. The denominator is the checks that reached that attempt. Running without the staged
change costs time too and is reported separately.

- Local attempts come from this clone's `trib commit` runs that started with a failure.
  The log records the temporary staged commit, evidence key, platform, time, duration, tests
  and bounded error output for each attempt, including the comparison with the base.
  Output may contain private data. The log stays in the common Git directory under
  `trib/retries`, shared by worktrees, with a 4 MiB limit. It can be removed between runs.
- Landing retries are the timed reruns seen in the same landing run for the same tip,
  stage and check after a failure. A worker may retry internally without a separate event.
- Two or more failing checks in one local invocation, landing run or commit's evidence
  appear together. The sources can overlap. Treat hints about a shared cause as leads.
- A tip returned by checks that later landed unchanged is a possible false handback.
  The base or environment might have changed. The report also lists checks that failed
  on landed commits, including evidence disproved by fresh verification.
- The report covers at most 14 days, limited by retained events, the last 1,000 commits
  and local history. Use `trib tests -retries -json` for the retained details, including
  local output. Use `-local` to read without fetching.

## Muting a test that fails at random

Until somebody mends it, such a test keeps handing back good work. You can have its failures not
count for a week:

```
$ trib tests mute TestCheckout -why "waits for a real clock, mended in cart/clock"
muting TestCheckout in test until Sat 2 Jan 14:20; it still runs, and trib tests shows how it does
$ trib tests unmute TestCheckout
```

- Only a test that `trib watch` saw fail and then pass on the same files can be muted, for 7 days
  at a time. Anyone who can push may do it, agents too. Muting it again starts a new week. trib
  never mutes one by itself.
- It counts at once, also for work in line, and in `trib commit` once the clone has fetched it.
  The parts of a muted test, such as `TestCheckout/empty`, are muted with it.
- A check that failed passes only if every test that failed is muted, and no other test that trib
  knows is missing from the report. So a panic that takes the other tests down still counts.
- The evidence says which tests that was, as `muted=`, and counts only while they are muted. Once
  the week is over, files that passed that way are checked again.
- trib can't see what a command does beside its tests. If it also cleans up or runs a linter,
  and that fails in the same run as a muted test, it isn't noticed. Give those a check of their own.
- `trib tests` lists mutes by expiry, who asked for them and why. It shows suppressed failures
  and consecutive observed passes since muting, up to the last 60 runs. Skips do not count
  as passes. Review a long streak before renewing. A mute in its final day is marked in the CLI
  and the page shows the time remaining.
  `trib events` has each of those. The mutes are on a branch, `trib/requests/@mute/main`, as a
  pause is, and [hotfixes](stages.md#hotfixes) go by them too.
- Tests on the page has the same: open a test and press "Mute for 7 days". It asks why. The page
  can't push, so it passes that on to `trib watch -page`, as with
  [promotions](stages.md#promoting), and who may promote there may mute.
- An older `trib watch` doesn't know mutes, so `trib tests mute` refuses until it is updated.

[![The Tests page: two muted tests, three that fail at random, one that got slower and two that never run](assets/demos/tests.png)](assets/demos/tests.png)

## Checks that test something new each time

A fuzzer or a simulation may choose what to test by the clock, for example with the hour as its
seed. `trib` runs a check that failed again, to see whether it fails at random, and that tells
nothing if the second run tests something else. So a check gets the time to go by in
`TRIB_BEGAN`, such as `2026-12-27T01:57:58Z`:

```yaml
checks:
  fuzz: ./fuzz --seed "$(printf %.13s "${TRIB_BEGAN:-$(date -u +%Y-%m-%dT%H)}")"
```

All tries have the same time, and so do the runs on other commits that show what broke it. After
a failure, `trib watch` keeps the time until the check passes, so a fix has to pass what failed.
It takes a new time if it was restarted meanwhile. The time isn't part of the evidence. A worker
or `trib watch` that is too old for this doesn't set it, hence the `date` in the example.

## Checks with parameters

A check can take parameters, so that one check serves as a quick look in one place and a
thorough one in another:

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

`with` lists all parameters and what they usually are. The command gets them as environment
variables. A stage or the rules for [hotfixes](stages.md#hotfixes) can set others where they use the
check, but only ones that `with` has, so a typo is an error.

The parameters are part of the command that evidence is about. So a pass with `30s` never
counts for `5m`, and neither does it the other way round, because trib can't know which of
them says more.

## Checks in containers

A check that needs its own software, such as a database or a compiler that the machine lacks, can
be a target in a Dockerfile. trib needs no setting for that, only a command:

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

- **The tools are part of the evidence.** The Dockerfile is one of the commit's files, so a change
  to it runs the check again, and is tried before it lands like any other change. Name the image
  by its digest, since trib can't see that a tag has moved. A check that declares its `files` has
  to include the Dockerfile and `.dockerignore`.
- **It stays fast.** BuildKit keeps the layers with the tools, and the cache mount keeps what your
  build tool knows. trib can't do that for it, as nothing in the container ends up in the checkout.
- **A pass can be an earlier one.** For the same files BuildKit repeats a pass without running
  anything, also when trib wants to check them [again from nothing](checks.md#what-stays-between-runs). It
  never repeats a failure. With `--no-cache-filter test` the check always runs, but then it doesn't
  get what the cache mount has either, so it is slower each time.
- Put `.git` in `.dockerignore`, or each new commit looks like a change.

Whoever may use Docker on a machine is as good as root there, and so are the checks. A
[worker](monitoring.md#running-checks-on-other-machines) that is a container itself usually can't start others,
for example on Railway. It can use a BuildKit on another machine, for which it needs no rights at
all. Add the client to the [worker image](monitoring.md#for-your-own-project) and set the address for checks.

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

Anyone who reaches that address can run what they like there, so give it
[TLS certificates](https://github.com/moby/buildkit#expose-buildkit-as-a-tcp-service) or keep it
on a private network.
