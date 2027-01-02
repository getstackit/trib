# Check and land a branch

## trib start

Tell others what you're working on before you have a commit. Switch to your branch first.

```sh
git switch -c cart
trib start "Round cart totals"
```

The title follows the branch into the queue. If [announcements](../landing.md#showing-what-you-work-on) are automatic,
you can leave this to `trib commit`.

Group branches for a task with `trib start -scope cart "Round cart totals"`. Choose one word without commas,
up to 128 bytes. Use [the same scope](../agents.md#who-made-each-change) on related branches.

## trib conflicts

See which files your last commit shares with the target and other branches. Commit your edits first if you want them
included in this comparison.

```sh
trib conflicts
```

Two branches can touch the same file and still merge. If TRIB reports a [conflict with the target](../landing.md#conflicts),
merge the target or restack before submitting.

## trib check

Test exactly what you staged. With no names, TRIB runs the stage's checks. To try just the check named `web` in `trib.yaml`,
run it from your branch.

```sh
git add web/cart.ts
trib check web
```

If you fix a failure, stage the fix before retrying. A pass with [unchanged inputs](../checks.md#checking-only-what-a-change-affects)
counts toward the next commit. Use `trib check -clean web` to rule out files left behind by an earlier run.

## trib commit

Check the staged files and make a Git commit with [evidence](../checks.md#evidence) for each pass. Unstaged edits stay out.

```sh
trib commit -wait 90s -m "Round cart totals"
```

Look for `skip` next to checks you already ran. Here the web test passed in `trib check web`.

```text
fast: checking staged files
  skip  web          already passed here, in 2ms
  pass  checkout     run 1ms, setup 6ms, queue 0s
  pass  api          run 1ms, setup 4ms, queue 601ms
```

On failure your edits stay staged. On [exit 3](../cli.md#exit-statuses) the checks keep running. Run the same command
again to finish the commit. Inspect the result with `git log -1 --format=%B`.

## trib land

Hand the current branch to a [watcher that can land work](../setup.md#turn-on-the-merge-queue). A message saying
**handed over** means you can move on. New commits stay out of the queue until you submit them too.
Use `-m` to override the landing title.

```sh
trib land
```

- To wait for a result, use `trib land -wait 90s`. Exit 3 leaves the request in line.
- To submit a [stack](../landing.md#landing-a-stack) with a merge per branch, run `trib land -with-below` at the top.
  To preview **one combined pull request**, use `trib land --stack --dry-run`. Review the members before running `trib land --stack`.
- If work comes back, [inspect the failure](queue.md#trib-explain), commit the fix and submit again.
  Reserve `-again` for retrying the same commits.

### Waiting for another branch

Run `trib land -after api` on an independent branch after submitting `api`. The watcher waits for the
published tip of `api` to reach the target before checking your branch for landing. A retry or a fix that
includes that tip counts. After a rewrite, review the replacement and run `trib land -after api` again.
To remove the requirement, withdraw the request with `trib drop` before resubmitting.

## trib reconcile

Check the current branch and any pending work it builds on. Name local branches to compare them from one checkout.

```sh
trib reconcile cart stock-api
```

For scripts, `trib reconcile -json cart` returns an array. Match `sha` to the **branch commit** you submitted,
even after the watcher creates a separate merge commit on the target.

```json
[
  {
    "branch": "cart",
    "sha": "eea3d2690fbcb4e817a311a1da9360baf92f3390",
    "state": "landed"
  }
]
```

While the request waits, the same row says `queued`. A newer tip can be `unsubmitted` while the previous one waits.
Look for `why` and `next` when work stops. Use [`trib status`](inspect.md#trib-status) for the whole queue.

### Following a task

Use `trib reconcile -scope cart` to include announced work, queued requests and recorded landings across clones.
Local branches known to the stack adapter can also appear before submission. Unpublished work in another clone
is invisible. Give each task a fresh scope.

Add `-wait 90s` for exit 0 when the known work has landed, 1 on handback, 2 for an unknown or incomplete
scope and 3 when work remains. With `-json` check the exit status even when rows were printed.

## trib drop

Withdraw the current branch from the queue and stop announcing it. Check the branch name first.

```sh
git branch --show-current
trib drop
```

The branch and its commits stay in Git. Run [`trib land`](#trib-land) if you decide to submit it later.
