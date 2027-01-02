# Inspect work and checks

## trib status

See which branches are in line, what the watcher is checking and how far each stage has got. To check a particular
branch from your clone, use [`trib reconcile`](branches.md#trib-reconcile).

```sh
trib status
```

If the report starts with **STUCK**, read the causes under [the dials](../monitoring.md#the-dials).
Use `trib status -json` for a snapshot a program can read.

## trib tui

Follow the queue, checks and workers in your terminal. Try it outside a repository with sample data first.

```sh
trib tui -demo
```

Drop `-demo` for your project. Press Tab to switch sections, the arrow keys to move, Enter for details and q to quit.

## trib events

Trace one branch through the queue. This shows up to ten events from the last two hours, oldest first.

```sh
trib events -work cart -since 2h -n 10
```

Combine filters to narrow the results. To stream only **new** failures, use `trib events -failed -n 0 -follow -json`.
Each line is one [event](../events.md). Use its `landing` or `run` ID to find related events.

## trib who

Find the branch, agents and pull requests behind a commit on the target. Give the original commit or the merge.

```sh
trib who -json HEAD
```

Use `landing.run` with `trib events -run` to investigate the batch. A state of `off-target` means the target does
not contain the commit. With `unrecorded`, the target contains it but has no matching TRIB landing.
Agent names and sessions are self-reported. Evidence lists checks recorded on the merge itself.

## trib evidence

Find out which checks passed for a commit and where they ran. Omit the commit for `HEAD`.

```sh
trib evidence confidence/fast
```

Replace `fast` with your stage. In this example, the watcher landed `eea3d269` as `c9c72d63`.
The web check still counted after the merge.

```text
c9c72d63 Round cart totals

fast
  web       passed in trib commit, as eea3d269 says, on linux/amd64
```

For a [report on repeated checks](../checks.md#where-landing-could-reuse-more-evidence),
run `trib evidence -stats -since 24h`. The statistics flags, including `-json`, require `-stats` and take no commit.

## trib times

Compare how long work spent in line with the time each check took.

```sh
trib times -json
```

Use the per-landing results to pick checks to try in [`trib bottlenecks`](#trib-bottlenecks).

Use `trib times -compare BEFORE AFTER` with two finished run IDs from `trib events -json`. Put `-json` before
the IDs for seconds and the signed change in elapsed time. The start offset includes everything before the
first attempt, including setup and waiting for workers. Check times include retries and can overlap.
A dash means the log has no observation for that check. Both runs must still be in the event log.

## trib tests

Find tests that sometimes fail on unchanged inputs and see what retries cost. If the list is empty,
check that your checks [report their test results](../setup.md#naming-the-tests-that-failed).

```sh
trib tests -retries
```

To [mute a flaky test](../setup.md#muting-a-test-that-fails-at-random), put its exact name **before** the flags.
For example, `trib tests mute TestCheckout -check web -why "Clock race in issue 42"` keeps running the test but
ignores its failures in `web`. Restore it with `trib tests unmute TestCheckout -check web`.

## trib bottlenecks

Estimate how much sooner work would land if checks whose names start with `test` took half as long.
Quote the pattern so the shell leaves it alone.

```sh
trib bottlenecks -since 24h -if 'test*=50%'
```

Compare the estimate with actual landing times [before changing your checks](../monitoring.md#finding-what-to-speed-up).
This uses recent runs and changes no settings.
