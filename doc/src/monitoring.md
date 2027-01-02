# Monitoring

## Watching

`trib watch` checks new commits as they arrive, every 10 seconds or as often as `-every` says. Leave it running on a machine that
can push to origin. It checks a failing commit once. To try the same one again, use `trib run`.

## Seeing what's happening

`trib serve` shows [a page](http://127.0.0.1:7337/), and `trib status` the same in the terminal. You can run both in any clone.

**Needs you** has failed deployments, then pull requests to approve, work that your [`risk` hook](hooks.md#saying-how-risky-work-is) holds, commits in quarantine and work handed back over three hours ago
that nobody has reserved to fix, then versions that a [promotion hook](adapters/promotion.md) holds or that are ready to promote. What holds up the most work comes first.

**The river** shows all work, from what people are busy with down to what has landed. A dot is a piece of work: hollow until it is
handed over, larger for more changed lines, with a ring for how many of its checks have passed. Joined dots are a stack. Hotfixes are
orange, what was put first is purple, and red means that something failed or conflicts.

[![Four branches in the merge queue](assets/demos/queue.png)](assets/demos/queue.png)

It ends in main, with a label for how far each stage has got. The commits between two labels are what the later stage doesn't
have yet.

[![Stage labels along the commit history](assets/demos/stages.png)](assets/demos/stages.png)

- Pick the name of a check that runs to see what it prints. That needs `trib watch -page`.
- Press `/` to search work, also by pull request or hash. What has landed says which environment has it. A link shows somebody else what you are looking at.
- Work shows up once it was pushed or [announced](landing.md#showing-what-you-work-on). It is left out after two weeks without a change,
  unless it has an open pull request.

### The dials

They are under Speed, and on the front page while they are outside their normal range. Pick one to see the likely cause and what to do.

| Dial | What it measures | Normal |
| --- | --- | --- |
| **Since queue moved** | How long nothing landed or came back while work was in line | up to 15 minutes, or 3 times the usual checks |
| **Time to land** | From handing over to landing, the median of the last hour | up to 3 times the usual checks |
| **Check duration** | The slowest check of a landing, the median of the last hour | up to 1.5 times the usual |
| **Runs that landed** | How many of the last 10 | 7 or more |
| **Newest version** | How long main has been ahead of what is ready for people to promote | up to 30 minutes |

To set your own limit:

```yaml
dials:
  time-to-land: 10m
```

`trib status` starts with `STUCK` if nothing lands or no version gets ready for that long. `trib status -json` has the `dials` with
their `causes`.

### Events

`trib events` prints one line for each thing that happened, and **Events** on the page has the same. `-follow` keeps going, and `-json`
is for programs. [EVENTS.md](events.md) has every kind and field, which you can also search by, as in
`kind:check-failed stage:fast`. trib keeps at least the last 5,000.

Every event of one landing has the same id in `landing`, and every event of one go at the checks the same in `run`. If a check was
interrupted, its event says why. That is no failure. A worker that went quiet has often run out of memory.

### Letting others see the page

The page only listens to its own machine. To open it up, set `TRIB_PASSWORD` to at least 20 random characters and pass
`-addr 0.0.0.0:7337`. Any user name works. Put HTTPS in front of it, or the password travels in the clear.

`/version` and `/health` answer without it, so that a stage can check the page.

With `trib watch -page https://…`, and the same password there, the page hears at once when something happens. Otherwise it looks every few
seconds while somebody has it open.

### Signing in with GitHub

With `trib serve -people github` people sign in with their own account, and a promotion has their name:

| Access to the repository on GitHub | On the page |
|---|---|
| write, maintain or admin | see everything, and promote |
| read, if the repository is private | see everything |
| read, if it is public, since everybody has that | nothing, unless you [let anyone look](public.md) |

It takes a GitHub App of your own:

1. Open this address with that of your page in place of `trib.example.com`, both times, and create
   the app: `https://github.com/settings/apps/new?name=trib-sign-in&url=https://trib.example.com&callback_urls[]=https://trib.example.com/signed-in&public=true&webhook_active=false&metadata=read`.
   It has to be public, or only its owner can sign in. That lets nobody into your page. An app that belongs to an organization can be
   private if only its members sign in.
2. Generate a client secret and a private key on the app's page, and install it on the repository.
3. Give `trib serve` the client ID, the secret and the whole key as `TRIB_ADAPTER_GITHUB_SIGN_IN_ID`,
   `TRIB_ADAPTER_GITHUB_SIGN_IN_SECRET` and `TRIB_ADAPTER_GITHUB_SIGN_IN_KEY`. In the image, set `TRIB_PEOPLE` to `github`. Elsewhere,
   `trib-people-github` has to be on the `PATH`.

Sessions expire after 30 days of inactivity. GitHub must confirm access every 5 minutes and before each promotion or mute.
Programs need `TRIB_PASSWORD`. Changing it signs everybody out.

For another way to sign in, [write an adapter](adapters/people.md).

### GitHub Enterprise

This was only tested with made-up answers. It should work with GitHub Enterprise Server and ghe.com.

- **Pull requests and stacks** go by the address of the remote. If that has another name for the server, set `GH_REPO` to
  `HOST/OWNER/REPO`.
- **Signing in, and connecting an account to `trib host`,** need `TRIB_ADAPTER_GITHUB_HOST`, such as `github.example.com`. Put that in
  the addresses for creating an app too.
- **The image** only knows github.com's SSH key. For another server, set `TRIB_KNOWN_HOSTS` to its line for `known_hosts`. If its
  certificate is from an authority of your own, build an image that trusts it.

### Listening instead of asking

`trib land -wait` and `trib events -follow` ask the remote every 3 seconds. With many agents, have them listen to the page instead:

```sh
export TRIB_PAGE=https://trib.example.org
export TRIB_NEWS_TOKEN=...   # the same as on the page
```

Set the token to at least 20 random characters where `trib serve` runs too. It only says that something happened, so agents don't get
the password, with which they could promote. This doesn't work with `trib host`.

## How long checks take

```
$ trib times
fast
  commit           finished          by      format  vet    test
  0254a07d         2026-12-23 02:12  commit  10ms    186ms  8.56s
  peak app memory                            -       94 MB  612 MB
```

Compare rows of the same kind, since they are often from different machines: `commit` and `land` come from evidence, `run` from the
watcher, and `clean` from its hourly checks from nothing.

`peak app memory` estimates the Linux check's peak anonymous memory, excluding filesystem cache and containers it starts.
`trib status` reports the whole worker's latest cgroup v2 sample. Compare application memory, filesystem cache and
shared memory (including tmpfs) separately. Worker logs include `worker_memory_at_end` when a job finishes.

### Finding what to speed up

```
$ trib bottlenecks
main, 100 landing runs from 2026-12-25 01:30 to 2026-12-25 22:00; -n looks at more

110 changes took 6m27s to land on average, usually 5m9s, and one in ten over 11m25s
  its own checks                   3m21s  52%
  in line behind other work        2m23s  37%
  runs with it that were given up  29s    8%
  runs with it that failed         14s    4%

60 runs passed their checks in 3m55s on average, of which the longest check took 2m35s

what would make those runs shorter, each by itself, and by how much at least
  checks as fast as in the clean run, which has them one at a time         1m33s  40%
  never waiting for a worker that has to start or is busy with other work  43s    18%
  one more check at the same time, on another machine                      16s    7%
  test-3 in half the time                                                  11s    5%
```

- If the clean run comes first, the machines are the limit. Then add workers, or make all checks do less.
- Halving one of several long checks gains little. Ask about all of them with `-if 'test*=50%'`, or `-if lint=10s`.
- It also lists why work was handed back, and which files conflicted. One that is often there may be worth splitting.
- After a change to the checks, `-since 2h` leaves out what ran before.

`trib events` says why a check ran again. For a profile of trib itself, see [below](#looking-into-a-running-trib).

### Scraping metrics

`trib serve` has Prometheus metrics at `/metrics`. If the page has a password, set `TRIB_METRICS_TOKEN` to a separate secret of at least
20 characters, which opens nothing else.

<!-- not tested: settings of Prometheus -->

```yaml
scrape_configs:
  - job_name: trib
    scheme: https
    scrape_interval: 30s
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/trib.token
    static_configs:
      - targets: [trib.example.org]
        labels:
          project: example
          branch: main
```

Scrape one page for each project and branch, or landings count twice. It answers with 503 if it can't read the repository, so watch
`up{job="trib"}`.

| Metric | What it is |
| --- | --- |
| `trib_time_to_land_seconds` | From handing over to landing, with holds and checks |
| `trib_landing_phase_seconds` | The same by `phase`: `approval`, `queue`, `verification` and `merge` |
| `trib_queue_requests`, `trib_queue_oldest_request_age_seconds` | Work by state |
| `trib_pool_slots`, `trib_pool_running_jobs`, `trib_pool_waiting_jobs` | Places on workers, and what runs and waits |
| `trib_worker_memory_bytes` | Application, filesystem cache and shared memory by worker |
| `trib_pool_unserved_kinds` | Kinds of work that no worker takes |
| `trib_stage_commits_behind`, `trib_stage_state` | How far each stage is |
| `trib_check_last_duration_seconds`, `trib_check_last_peak_memory_bytes` | The latest run of each check |
| `trib_tests`, `trib_tests_muted`, `trib_test_runs_14d`, `trib_test_flaky_runs_14d`, `trib_test_flaky_seconds_14d` | [Single tests](setup.md#naming-the-tests-that-failed) |
| `trib_answer_seconds` | How long the page takes to answer, by `answer` |

```promql
histogram_quantile(0.90, rate(trib_time_to_land_seconds_bucket[1d]))
rate(trib_landing_phase_seconds_sum[1d]) / rate(trib_landing_phase_seconds_count[1d])
```

Work that lands together counts once for each piece, so don't add these up to learn how busy the workers are.

### Tracing landings

`trib-traces-otlp` sends each landing as an [OpenTelemetry](https://opentelemetry.io) trace, over HTTP as JSON. Run it anywhere with a
clone:

```sh
docker run -d -p 127.0.0.1:16686:16686 -p 127.0.0.1:4318:4318 jaegertracing/jaeger:latest
trib events -json -n 5000 | trib-traces-otlp
```

That sends what has happened, and ends. This keeps sending, with a link to your page:

```sh
trib events -follow -json -n 5000 | trib-traces-otlp -new -page https://trib.example.org
```

In a trace, `RUN land` is all of it, `held` is time waiting for something such as an approval, and `try` is one run of the checks. Work
that was tried together has the same `trib.run.id`.

| Variable | What it sets |
| --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Where to send traces, without `/v1/traces`. It is `http://localhost:4318` if left out |
| `OTEL_EXPORTER_OTLP_HEADERS` | Headers such as a token, as `authorization=Bearer%20...` |
| `OTEL_RESOURCE_ATTRIBUTES` | What else to put on each trace, such as `deployment.environment.name=production` |
| `OTEL_SERVICE_NAME` | The name to list the traces under, instead of `trib` |

## Watching from a server

There are two images. Neither has your project's tools:

| Image | What for |
|---|---|
| `ghcr.io/getstackit/trib` | `watch`, the default, `serve` for the page, or [`host`](#several-projects) |
| `ghcr.io/getstackit/trib-worker` | running the checks, see [below](#running-checks-on-other-machines) |

Give the first one `watch -land` as its command, or `serve` for the page, in a container of its own. Leave out `-land` to only move
tags. On Railway, put `tini -- trib-start` in front.

| Variable | On | What it is |
| --- | --- | --- |
| `TRIB_REPO` | both | The address of your repository |
| `TRIB_DEPLOY_KEY` | both | The private half of a GitHub deploy key. With write access for `watch`, read-only for the page |
| `TRIB_PASSWORD` | both | The page's password, at least 20 characters. `PORT` is the page's port, or else 8080 |
| `TRIB_PAGE` | watch | The page's address, for promoting there and for the webhook |
| `TRIB_WORKERS`, `TRIB_WORK_PASSWORD` | watch | The address for [workers](#running-checks-on-other-machines), such as `:7338`, and their password |
| `TRIB_ADAPTER_GITHUB_TOKEN` | watch | For [pull requests](landing.md#asking-for-a-persons-approval): a [fine-grained token](https://github.com/settings/personal-access-tokens/new) for this repository, with read access to them |
| `TRIB_ADAPTER_RAILWAY_TOKEN`, `TRIB_ADAPTER_RAILWAY_SERVICES` | watch | For [deploying to Railway](railway.md): a project token for production, and the services, such as `page,watcher`. For a stage called `staging`, add `_STAGING` to both |

**Checks run whatever is in the queue.** Use workers for them, or `-check-user` to run them as a user who can't read the key. They can
still read the repository and use the network, so keep the container off networks with other services, and give it no other secrets.

**Hearing from GitHub.** Without this, trib looks for new work every 10 seconds.

1. Make a secret, for example with `openssl rand -hex 32`, and set it as `TRIB_ADAPTER_GITHUB_WEBHOOK_SECRET` where the page runs. The
   watcher needs `TRIB_PAGE` and `TRIB_PASSWORD`.
2. In the repository's settings on GitHub, add a webhook to the page's address with `/hooks/forge` at the end. Its content type is
   `application/json`.
3. Pick pushes, pull requests, pull request reviews and issue comments.

### Reading check logs

Set `TRIB_LOG_FORMAT` to `json` (default in images) or `text`. Count checks once with `component=watcher`
and `event=check.completed`. Match `queue_ms`, `setup_ms` and `run_ms` to worker logs by `job_id`.

Compare `overlap_ms` in `worker.job.resources` for time sharing a worker. To log phase `timings` in the worker's
`check.completed`, append elapsed milliseconds with `echo "compile 150" >> "$TRIB_TIMINGS"` when set (checks without secrets).

### Looking into a running trib

If trib is slow, stuck or takes too much memory, run this in its clone, which is `/srv/repo` in the images:

```sh
trib profile goroutines                       # what everything in trib watch waits for, as text
trib profile cpu -for 30s > cpu.pprof         # then go tool pprof cpu.pprof
trib profile heap -of serve > heap.pprof      # what holds memory
trib profile trace -for 10s > trace.out       # then go tool trace trace.out
```

Only the user that runs trib can do this.

## Running checks on other machines

With workers, `trib watch` only merges and keeps the queue, and every command in `trib.yaml` runs elsewhere:

```sh
# Both need the same password, of at least 20 characters.
export TRIB_WORK_PASSWORD=...
trib watch -land -workers :7338                                  # needs a key that can push
trib work -for http://watcher.internal:7338 -take fast=2,soak=1  # in a clone, or after git init
```

A worker needs no key: it gets commits from `trib watch` and can't push. Whoever has the password can read the repository and claim that
checks passed. The connection isn't encrypted, so keep it on a private network or put HTTPS in front.

**What a worker takes.** `-take fast=4,soak=3,other=1 -most 5` runs up to four checks of the stage `fast`, three of `soak` and one of any
other stage, and never more than five. Without it, a worker takes everything, as many as it has cores. Work that somebody waits for goes
first, but a slow check that runs isn't stopped for it at once, so leave room. If no worker takes a stage, its checks wait.

**What checks on a worker share.** The home directory, and so the caches of build tools. Each has its own checkout and `TMPDIR`. With
`-check-user`, each [project](#one-watcher-for-all-projects) also has its own user and home. For a port or a database, use `TRIB_SLOT`, a number from 0 that no other check there has at the time.

**Stopping one.** On SIGTERM it finishes what it runs, so allow time for that: on Railway, set the draining time to 600 seconds. If it
stops at once or goes quiet for 30 seconds, another worker gets its checks. One that did that to two workers counts as failed.

**As many as there is work for.** An [adapter](adapters/workers.md) can start and stop workers:

```sh
export TRIB_ADAPTER_LOCAL_WORKER='trib work -for http://localhost:7338 -take fast=2'
trib watch -land -workers :7338 -scale 1-4 -scale-with local
```

trib adds workers after 15 seconds of waiting and returns to the minimum after one idle minute.
With [draining](adapters/workers.md#with-railway), it can shrink to the last two minutes’ peak number of busy workers.

[![Four workers with what each one runs, for how long, and a check that waits for a place](assets/demos/workers.png)](assets/demos/workers.png)

### For your own project

Run `ghcr.io/getstackit/trib-worker` with `TRIB_WATCHER`, the address of the watcher, and `TRIB_WORK_PASSWORD`. `TRIB_TAKE` and `TRIB_MOST`
are its `-take` and `-most`. `TRIB_SCALE`, on the watcher, is its `-scale`, with the name of the worker's service in
`TRIB_ADAPTER_RAILWAY_WORKER`.

It installs what your `mise.toml` asks for with [mise](https://mise.jdx.dev), so a check that has `files` has to include that. It also has a C
compiler and Python. If you need more, build on it:

```dockerfile
FROM ghcr.io/getstackit/trib-worker:latest
RUN apt-get update && apt-get install -y --no-install-recommends postgresql
```

The worker image leaves Git LFS files as pointers. If a check needs their contents, configure access to an LFS server
and fetch the files in the check, or set `GIT_LFS_SKIP_SMUDGE=0` on a worker with access during checkout. The watcher's
Git endpoint serves no LFS objects. On older images, to skip unused downloads, set `GIT_LFS_SKIP_SMUDGE=1` and add
`GIT_LFS_SKIP_SMUDGE` to `TRIB_ENV`.

Checks run without root and don't get the container's variables. Name those that your tools need in `TRIB_ENV`, such as
`TRIB_ENV="RUSTUP_HOME CARGO_HOME"`.

## Running checks on GitHub Actions

A slow check can run on GitHub's machines instead:

```yaml
checks:
  integration:
    run: go test ./integration/...
    runs_on: github
```

That suits checks that take minutes, since a machine takes about 10 seconds to come and then has to get your tools. trib still
decides what lands. If GitHub can't run it, trib says so, and doesn't use a worker instead.

1. Run `trib watch` [with workers](#running-checks-on-other-machines), and with `trib-exec-github` on its `PATH`. The image has it.
2. Let its login write actions: `TRIB_ADAPTER_GITHUB_TOKEN`, or the [app](#several-projects). After you add that to an app, accept
   it for each account where it is installed.
3. Land this as `.github/workflows/trib-run.yml` before you use `runs_on`. Only change what comes before the step `Run`.

<!-- not tested: a workflow of GitHub, not a trib.yaml -->
```yaml
name: trib check
run-name: trib checks ${{ inputs.check }}
on:
  workflow_dispatch:
    inputs:
      kind: {required: true, description: Check or step}
      stage: {description: Stage name}
      secret_names: {description: Requested names}
      check: {required: true, description: Its name in trib.yaml}
      commit: {required: true, description: What to check}
      command: {required: true, description: What to run}
      began: {description: When the check began}
      fresh: {description: Whether to start without a cache, default: "false"}
permissions:
  contents: read
jobs:
  check:
    runs-on: ubuntu-latest
    timeout-minutes: 60
    steps:
      - uses: actions/checkout@v7
        with: {ref: "${{ inputs.commit }}", persist-credentials: false}
      # Set up your tools here.
      - name: Run
        env:
          COMMAND: ${{ inputs.command }}
          TRIB_BEGAN: ${{ inputs.began }}
          KIND: ${{ inputs.kind }}
          SECRET_NAMES: ${{ inputs.secret_names }}
        run: |
          echo "trib: the job starts here"
          test "$KIND" = check && test -z "$SECRET_NAMES" || exit 1
          sh -c "$COMMAND"
```

- `fresh` is `true` when a check failed and runs again. Skip your cache then.
- `trib commit` leaves these checks to landing.
- The checkout only has the [files](checks.md#checking-only-what-a-change-affects) that the check declares.
- They can't have `tests`, `env` or `needs`.
- On a public repository, anyone can read the command and its output.
- Each takes about 12 requests a minute, of the 5,000 an hour that GitHub allows.

### Running steps there

A [step](release-script.md) can have `runs_on` too, also with `secrets`:

```yaml
steps:
  publish:
    runs_on: github
    run: script/publish
    secrets: [TAP_TOKEN]
```

The workflow above refuses these. In yours, allow the `kind` `step`, the name in `check`, the `stage`, and the exact
`secret_names`, and take the secrets from GitHub. Never pass one as an input. Run a fixed command that you reviewed.

A step starts once. If trib loses the answer, look at the run before you promote again. These steps can't use `gives`.

## Several projects

`trib host` looks after any number of repositories, with one page for all:

```sh
export TRIB_PASSWORD=...                      # at least 20 characters
docker run -d --name trib -p 8080:8080 -v trib:/data -e TRIB_PASSWORD ghcr.io/getstackit/trib host
```

Open it and add a project by its address. The page then has a command that starts a worker for it, which can be on any machine, and a
switch for landing, which is off at first. Checks never run on the host.

**Repositories on GitHub.** "Connect an account" makes a GitHub App that belongs to you, and then you pick repositories from a list. If a
rule protects main, let the app bypass it before you turn landing on. Without an app, a host reaches public repositories and what
`TRIB_DEPLOY_KEY` opens. Outside the image, start it with `trib host -connect github`.

- Keep `/data`. The workers' passwords come from a secret in it.
- Everybody with the password can change all projects.
- [Run the host and worker on Railway](railway.md).

### One watcher for all projects

If you would rather run the parts yourself, with the same workers for every project:

```sh
export TRIB_PROJECTS="one=https://github.com/you/one.git two=https://github.com/you/two.git"
export TRIB_WORK_PASSWORD=...
trib host -watch -addr :7338 -page https://trib.example.com -connect github -- -land -ahead
trib host -pages -people github
trib work -for http://watcher.internal:7338 -take fast=2,soak=1
```

The image does this for `trib-start watch` and `trib-start serve` once `TRIB_PROJECTS` is set. Give both the same projects in the same
order. What comes after `--` goes to each `trib watch`.

- **Only share workers between projects whose people trust each other.** [Separate worker pools](railway.md#separate-worker-pools) otherwise.
- **Start workers as root with `-check-user checks`,** as the image does. Each project's checks then run as a user of their own, such as
  `checks-one`, and can't read or change another project's files, caches or programs. Its home starts as a copy of that of `checks`, so put
  tools and warm caches there. They still share `/tmp`, the network and local ports. trib makes the users with `useradd`. Without that, make
  them yourself.
- **Keep one project from filling the workers** with `trib work -most-of one=1`, or `TRIB_MOST_OF`. Each worker then runs at most one check
  of that project at a time, even if it has nothing else to do.
- **Keep a private project apart** with `trib work -alone one`, or `TRIB_ALONE`, on all workers. Its checks then never run beside another
  project's, which could reach a test database on a local port. A worker lets what runs there end first and starts nothing else until the
  private project's check is done, so have enough workers for both.
- What adapters are told in `TRIB_ADAPTER_...`, such as the token that deploys, only goes to the project in `-deploys one`, or
  `TRIB_DEPLOYS`. `-share TRIB_ADAPTER_GITHUB_` gives what begins like that to all.
- With `-people github`, people see the projects whose repositories they can push to, or can read if they are private. Install the
  [app for signing in](#signing-in-with-github) on all of them.

To add another one, follow [these steps](add-project.md).

**The app that the watcher logs in with** takes the place of deploy keys. [Make one](https://github.com/settings/apps/new) without a webhook,
with these permissions, and install it on each repository:

| Permission | Access |
| --- | --- |
| Contents, workflows | Read and write |
| Pull requests, issues | Read |
| Checks | Read and write, to [show on GitHub](landing.md#showing-it-on-github) where work stands |
| Actions | Read and write, to [run checks there](#running-checks-on-github-actions) |

Set `TRIB_ADAPTER_LOGIN_GITHUB_APP_ID` to its App ID and `TRIB_ADAPTER_LOGIN_GITHUB_APP_KEY` to a private key of it. Don't use the app that
people sign in with, since whoever gets into the page could then push.

If a rule on `main` requires GitHub's own checks, put it in a ruleset with this app on the bypass list. Those checks never run on what trib
pushes.
