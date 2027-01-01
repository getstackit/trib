# Verification, workers and servers

## trib run

Verify the latest commit of the target branch once. The first stage runs by default. A pass moves its confidence tag.
To verify a local `main` without publishing that tag, use the following command.

```sh
trib run -local
```

Inspect the resulting tags with `trib status -local`. To test staged files before committing, use
[`trib check`](branches.md#trib-check).

## trib watch

Keep checking new commits across all stages. To verify commits without taking work from the queue,
start the watcher without `-land`.

```sh
trib watch -every 30s
```

**To enable landing**, first [check who can push and where checks run](../setup.md#turn-on-the-merge-queue).
Run `trib watch -managed -land` in your checkout to have TRIB create and reuse a separate repository for the watcher.
It shares the watcher across this clone's worktrees. Keep the command running. If you already have a dedicated clone,
use `trib watch -land` there. Both need permission to push to `origin` and
[delete landed branches](../landing.md#branches-that-landed) by default. Use `trib status` in another clone to confirm that the watcher is reporting.

For [parallel batches](../landing.md#tuning-the-queue), `-ahead` needs both `-land` and `-workers`.
Read [how automatic recovery works](../recovery.md#a-check-broke-on-main) before enabling `-revert` or `-quarantine`.

## trib depot

[Set the password and choose a volume](../railway.md#run-a-depot) before listening on a private network.

```sh
trib depot -dir /data/depot -addr :7339 -size-gib 40
```

To [reuse a build](../checks.md#sharing-build-outputs), give its toolchain and output path.

```sh
trib depot build -key "node-$(node -v)" -out dist -- npm run build
```

## trib work

Run checks for a watcher started with `-workers`. Set the same `TRIB_WORK_PASSWORD` on both machines.
Use a [private network or HTTPS](../monitoring.md#running-checks-on-other-machines).

```sh
trib work -for http://watcher.internal:7338 \
  -take fast=2,other=1 -most 2
```

This worker can run two checks at once, at most one outside `fast`. Make sure at least one worker accepts each stage.
The watcher delegates all checks when `-workers` is set.

With a Linux cgroup v2 CPU quota, each check gets the quota divided by the worker's maximum concurrent checks,
rounded down to at least one job. To override the defaults, set `CARGO_BUILD_JOBS`, `RAYON_NUM_THREADS`,
`GOMAXPROCS`, `MISE_JOBS` or `CMAKE_BUILD_PARALLEL_LEVEL` in the check's [`with`](../setup.md#checks-with-parameters).

Use `-most 1` for memory-intensive builds. With `taskset` installed, as in the worker image, a single check
sees only the CPUs allowed by the quota in its affinity mask. This also limits tools that size their own
worker pools from that mask.

## trib serve

Open the [dashboard](../monitoring.md#seeing-whats-happening) for one repository. Visit
[127.0.0.1:7337](http://127.0.0.1:7337/) on the same machine.

```sh
trib serve
```

Before listening on another interface, [set up access](../monitoring.md#letting-others-see-the-page).
Keep the watcher running separately.

## trib host

Manage [several projects](../monitoring.md#several-projects) from a shared dashboard. Set `TRIB_PASSWORD` first
and choose a persistent directory for the settings and clones.

```sh
trib host -dir trib-host
```

For a dedicated worker, follow the instructions on the dashboard. For workers that take checks from every project you add,
set the same random `TRIB_WORK_PASSWORD` on the host and workers. Run `trib host -workers :7338` and
`trib work -check-user checks -for http://host.internal:7338` on a [private network](../monitoring.md#one-watcher-for-all-projects).
In the host image set `TRIB_WORKERS=:7338` and keep that port private.
When [running the services separately](../monitoring.md#one-watcher-for-all-projects), put watcher flags after
`--`, as in `trib host -watch -addr :7338 -- -land`.

## trib profile

Capture a profile as the same user and in the same clone as the running service.
Put the profile type first. Redirect binary profiles to a file.

```sh
trib profile cpu -of watch -for 30s > watch.pprof
go tool pprof watch.pprof
```

To see [what the watcher is waiting for](../monitoring.md#looking-into-a-running-trib), use `trib profile goroutines`.
It prints plain text.
